package eventbus

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/segmentio/kafka-go"
	"github.com/shopclass/commerce/platform/observability"
	"go.opentelemetry.io/otel/attribute"
)

// Batched consumption: several messages from one partition share one
// database transaction, saving a pool acquire, BEGIN and COMMIT (fsync) per
// message.
//
// Handlers keep their per-message shape. They open their transaction with
// Begin(ctx, db) instead of db.Begin(ctx); inside a batch that returns the
// shared transaction, whose Commit and Rollback are no-ops, and the runner
// commits once. If any message in a batch fails (handler error, deadlock,
// failed commit) the whole batch is rolled back and its messages are replayed
// one at a time through the normal path, with the same retry and dead-letter
// rules as Consume. Handlers must therefore stay idempotent (inbox table) and
// must not cause effects outside the database.

type batchTxKey struct{}

// sharedTx is the batch transaction as seen by one handler.
type sharedTx struct{ pgx.Tx }

func (sharedTx) Commit(context.Context) error   { return nil }
func (sharedTx) Rollback(context.Context) error { return nil }

// Begin returns the batch transaction when ctx belongs to a batched
// consumer, and a new transaction otherwise.
func Begin(ctx context.Context, db *pgxpool.Pool) (pgx.Tx, error) {
	if tx, ok := ctx.Value(batchTxKey{}).(pgx.Tx); ok {
		return sharedTx{tx}, nil
	}
	return db.Begin(ctx)
}

// ConsumeBatched is Consume with opt-in transaction batching. Batch size
// comes from KAFKA_CONSUMER_BATCH_SIZE (default 1 = off).
//
// Measured on the orders saga (2026-12-01, 360-order burst): batches of 32
// gave no p50 gain and a worse tail (p99 10–18 s vs 9 s), because commits
// cost ~1 ms there and larger transactions hold order-row locks that other
// consumer groups wait on. Enable it where commit latency dominates, e.g.
// remote or synchronously replicated databases.
func ConsumeBatched(ctx context.Context, brokers []string, topic, group string, db *pgxpool.Pool, handler func(context.Context, []byte) error) error {
	size := consumerBatchSize()
	if size <= 1 {
		return Consume(ctx, brokers, topic, group, handler)
	}
	workers := consumerWorkers()
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		go func() {
			errs <- runWithReconnect(ctx, func(ctx context.Context) error {
				return consumeBatches(ctx, brokers, topic, group, db, size, handler)
			}, time.Second, 30*time.Second)
		}()
	}
	var first error
	for i := 0; i < workers; i++ {
		if err := <-errs; err != nil && first == nil {
			first = err
		}
	}
	return first
}

func consumerBatchSize() int {
	size, err := strconv.Atoi(os.Getenv("KAFKA_CONSUMER_BATCH_SIZE"))
	if err != nil || size < 1 {
		return 1
	}
	if size > 500 {
		return 500
	}
	return size
}

// batchLinger is how long to wait for more already-buffered messages after
// the first one arrives. It only collects what is queued; it never delays an
// idle partition's single message by more than this.
const batchLinger = 2 * time.Millisecond

func consumeBatches(ctx context.Context, brokers []string, topic, group string, db *pgxpool.Pool, size int,
	handler func(context.Context, []byte) error) error {
	options := RetryOptions{InitialDelay: time.Second, MaxDelay: 30 * time.Second}
	r := kafka.NewReader(kafka.ReaderConfig{Brokers: brokers, Topic: topic, GroupID: group, MinBytes: 1, MaxBytes: 10e6,
		CommitInterval: time.Second, MaxWait: 10 * time.Second, Dialer: newDialer()})
	defer r.Close()
	dlqTopic := topic + ".dlq"
	if err := ensureDLQTopic(ctx, brokers, dlqTopic); err != nil {
		return fmt.Errorf("ensure DLQ topic %q: %w", dlqTopic, err)
	}
	dlq := newWriter(brokers, dlqTopic)
	defer dlq.Close()

	batch := make([]kafka.Message, 0, size)
	for {
		first, err := r.FetchMessage(ctx)
		if err != nil {
			return err
		}
		batch = append(batch[:0], first)
		for len(batch) < size {
			lingerCtx, cancel := context.WithTimeout(ctx, batchLinger)
			next, err := r.FetchMessage(lingerCtx)
			cancel()
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				break // nothing more buffered
			}
			batch = append(batch, next)
		}

		started := time.Now()
		batchErr := runBatch(ctx, db, topic, group, batch, handler)
		elapsed := time.Since(started)
		if batchErr == nil {
			for _, message := range batch {
				observability.RecordConsumed(group, started.Sub(message.Time), elapsed/time.Duration(len(batch)))
			}
		} else {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			observability.RecordBatchFallback()
			if len(batch) > 1 {
				log.Printf("batch of %d from %s failed; replaying one by one: %v", len(batch), topic, batchErr)
			}
			for _, message := range batch {
				handlerStarted := time.Now()
				spanCtx, span := startConsumeSpan(ctx, topic, group, message)
				attempts, handlerErr, waitErr := handleWithRetry(spanCtx, options, topic, message.Value, handler, sleepContext)
				endConsumeSpan(span, attempts, handlerErr)
				observability.RecordConsumed(group, handlerStarted.Sub(message.Time), time.Since(handlerStarted))
				if waitErr != nil {
					return waitErr
				}
				if handlerErr != nil {
					if err := deadLetter(ctx, dlq, topic, message, attempts, handlerErr); err != nil {
						return err
					}
				}
			}
		}
		if err := r.CommitMessages(ctx, batch...); err != nil {
			return err
		}
	}
}

// runBatch applies every message in one transaction, or none of them.
func runBatch(ctx context.Context, db *pgxpool.Pool, topic, group string, batch []kafka.Message,
	handler func(context.Context, []byte) error) error {
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	batchCtx := context.WithValue(ctx, batchTxKey{}, tx)
	for _, message := range batch {
		spanCtx, span := startConsumeSpan(batchCtx, topic, group, message)
		err := handler(spanCtx, message.Value)
		span.SetAttributes(attribute.Bool("shopclass.batched", true))
		span.End()
		if err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func deadLetter(ctx context.Context, dlq *kafka.Writer, topic string, message kafka.Message, attempts int, handlerErr error) error {
	envelope, err := json.Marshal(dlqEnvelope{
		SourceTopic: topic,
		Attempts:    attempts,
		Error:       handlerErr.Error(),
		FailedAt:    time.Now().UTC(),
		Payload:     append([]byte(nil), message.Value...),
	})
	if err != nil {
		return fmt.Errorf("encode DLQ message: %w", err)
	}
	if err := dlq.WriteMessages(ctx, kafka.Message{Key: message.Key, Value: envelope}); err != nil {
		return fmt.Errorf("publish DLQ message: %w", err)
	}
	observability.RecordDLQMessagePublished()
	log.Printf("dead-lettered message from %s after %d attempt(s): %v", topic, attempts, handlerErr)
	return nil
}
