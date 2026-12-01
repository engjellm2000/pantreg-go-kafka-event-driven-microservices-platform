package eventbus

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/segmentio/kafka-go"
)

const (
	outboxBatchTimeout = 10 * time.Second
	outboxBatchSize    = 500
	// outboxDefaultPoll is the idle poll interval (OUTBOX_POLL_INTERVAL).
	// The claim query uses a partial index on unpublished rows, so an idle
	// poll costs one index probe.
	//
	// LISTEN/NOTIFY was measured and rejected: NOTIFY takes a database-wide
	// lock at commit, serialising every transaction that writes an event
	// (checkout throughput collapsed under load).
	outboxDefaultPoll = 100 * time.Millisecond
)

// RunOutboxRelay publishes pending outbox records until cancellation.
//
// Throughput: each batch (up to 500 events) is written to Kafka with one
// WriteMessages call per topic on long-lived writers and marked published
// with a single UPDATE. Latency: the relay polls every 100ms when idle and
// drains without waiting while batches come back full. Failures back off
// exponentially.
func RunOutboxRelay(ctx context.Context, db *pgxpool.Pool, brokers []string) {
	writers := newWriterCache(brokers)
	defer writers.Close()
	go purgePublishedOutbox(ctx, db)
	runOutboxRelay(ctx, func(ctx context.Context) (int, error) {
		batchCtx, cancel := context.WithTimeout(ctx, outboxBatchTimeout)
		defer cancel()
		return publishOutboxBatch(batchCtx, db, writers, outboxBatchSize)
	}, nil, outboxPollInterval(), time.Second, 30*time.Second)
}

func outboxPollInterval() time.Duration {
	interval, err := time.ParseDuration(os.Getenv("OUTBOX_POLL_INTERVAL"))
	if err != nil || interval < 10*time.Millisecond || interval > 10*time.Second {
		return outboxDefaultPoll
	}
	return interval
}

func runOutboxRelay(ctx context.Context, publish func(context.Context) (int, error), wake <-chan struct{},
	pollInterval, retryInitial, retryMax time.Duration) {
	failures := 0
	for {
		if ctx.Err() != nil {
			return
		}
		published, err := publish(ctx)
		if ctx.Err() != nil {
			return
		}
		delay := pollInterval
		if err != nil {
			failures++
			delay = retryDelay(retryInitial, retryMax, failures)
			log.Printf("outbox relay failed; retrying in %s: %v", delay, err)
		} else {
			failures = 0
			if published >= outboxBatchSize {
				continue // more is waiting: drain without sleeping
			}
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-wake:
			timer.Stop()
		case <-timer.C:
		}
	}
}

// purgePublishedOutbox deletes published rows older than
// OUTBOX_RETENTION_HOURS (default 72) in small batches, keeping the outbox
// table and its indexes small.
func purgePublishedOutbox(ctx context.Context, db *pgxpool.Pool) {
	hours, err := strconv.Atoi(os.Getenv("OUTBOX_RETENTION_HOURS"))
	if err != nil || hours < 1 {
		hours = 72
	}
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()
	for {
		for {
			tag, err := db.Exec(ctx, `DELETE FROM outbox WHERE id IN (SELECT id FROM outbox
				WHERE published_at IS NOT NULL AND published_at < now() - ($1::bigint * interval '1 hour') LIMIT 5000)`, hours)
			if err != nil || tag.RowsAffected() < 5000 {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

type writerCache struct {
	mu      sync.Mutex
	brokers []string
	writers map[string]*kafka.Writer
}

func newWriterCache(brokers []string) *writerCache {
	return &writerCache{brokers: brokers, writers: map[string]*kafka.Writer{}}
}

func (c *writerCache) get(topic string) *kafka.Writer {
	c.mu.Lock()
	defer c.mu.Unlock()
	if writer, ok := c.writers[topic]; ok {
		return writer
	}
	writer := newWriter(c.brokers, topic)
	writer.BatchSize = outboxBatchSize
	writer.BatchTimeout = time.Millisecond
	c.writers[topic] = writer
	return writer
}

func (c *writerCache) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, writer := range c.writers {
		_ = writer.Close()
	}
}

type pendingEvent struct {
	id      string
	topic   string
	key     string
	payload []byte
}

// PublishOutboxBatch publishes up to limit records once (used by tools and
// tests); services use RunOutboxRelay.
func PublishOutboxBatch(ctx context.Context, db *pgxpool.Pool, brokers []string, limit int) error {
	writers := newWriterCache(brokers)
	defer writers.Close()
	_, err := publishOutboxBatch(ctx, db, writers, limit)
	return err
}

// publishOutboxBatch claims pending rows (oldest first, never overtaking an
// earlier unpublished event for the same topic and key), writes them to Kafka
// in one call per topic and marks them published in one statement. On any
// Kafka error nothing is marked, so delivery stays at-least-once.
func publishOutboxBatch(ctx context.Context, db *pgxpool.Pool, writers *writerCache, limit int) (int, error) {
	if limit < 1 {
		return 0, fmt.Errorf("outbox batch limit must be positive")
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `SELECT o.id,o.topic,o.event_key,o.payload FROM outbox o
		WHERE o.published_at IS NULL
		AND NOT EXISTS (
			SELECT 1 FROM outbox earlier
			WHERE earlier.topic=o.topic AND earlier.event_key=o.event_key
			AND earlier.published_at IS NULL
			AND (earlier.occurred_at,earlier.id) < (o.occurred_at,o.id)
		)
		ORDER BY o.occurred_at,o.id LIMIT $1 FOR UPDATE OF o SKIP LOCKED`, limit)
	if err != nil {
		return 0, err
	}
	pending := make([]pendingEvent, 0, limit)
	for rows.Next() {
		var event pendingEvent
		if err := rows.Scan(&event.id, &event.topic, &event.key, &event.payload); err != nil {
			rows.Close()
			return 0, err
		}
		pending = append(pending, event)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(pending) == 0 {
		return 0, tx.Commit(ctx)
	}

	byTopic := map[string][]kafka.Message{}
	topics := []string{}
	ids := make([]string, 0, len(pending))
	for _, event := range pending {
		if event.topic == "" || event.key == "" || len(event.payload) == 0 {
			return 0, fmt.Errorf("outbox record %q is missing topic, key, or payload", event.id)
		}
		if _, ok := byTopic[event.topic]; !ok {
			topics = append(topics, event.topic)
		}
		byTopic[event.topic] = append(byTopic[event.topic], kafka.Message{Key: []byte(event.key), Value: event.payload})
		ids = append(ids, event.id)
	}
	for _, topic := range topics {
		if err := writers.get(topic).WriteMessages(ctx, byTopic[topic]...); err != nil {
			return 0, err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE outbox SET published_at=now() WHERE id = ANY($1)`, ids); err != nil {
		return 0, err
	}
	return len(pending), tx.Commit(ctx)
}
