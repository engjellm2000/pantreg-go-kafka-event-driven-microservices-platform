package eventbus

import (
	"strings"

	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/segmentio/kafka-go"
	"github.com/shopclass/commerce/platform/observability"
)

// Consume commits a Kafka message only after its handler succeeds. Handlers
// therefore must implement their state effect and inbox entry in one database
// transaction.
//
// Errors are classified: malformed payloads and errors wrapped with Permanent
// are dead-lettered immediately; every other error is treated as transient
// (database or broker unavailable) and retried with capped backoff until it
// succeeds, so an outage delays events instead of skipping them. A stuck
// partition shows up as consumer lag, which is alerted on.
//
// KAFKA_CONSUMER_WORKERS (default 3) readers join the group in-process so
// separate partitions are handled in parallel; per-key ordering is kept
// because a partition is owned by one reader at a time.
func Consume(ctx context.Context, brokers []string, topic, group string, handler func(context.Context, []byte) error) error {
	workers := consumerWorkers()
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		go func() {
			errs <- runWithReconnect(ctx, func(ctx context.Context) error {
				return ConsumeWithRetry(ctx, brokers, topic, group, RetryOptions{InitialDelay: time.Second, MaxDelay: 30 * time.Second}, handler)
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

func consumerWorkers() int {
	workers, err := strconv.Atoi(os.Getenv("KAFKA_CONSUMER_WORKERS"))
	if err != nil || workers < 1 {
		return 3
	}
	if workers > 32 {
		return 32
	}
	return workers
}

// PermanentError marks a handler failure that can never succeed on retry.
type PermanentError struct{ Err error }

func (e PermanentError) Error() string { return e.Err.Error() }
func (e PermanentError) Unwrap() error { return e.Err }

// Permanent wraps err so the consumer dead-letters the message immediately.
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return PermanentError{Err: err}
}

// Permanentf formats a permanent error.
func Permanentf(format string, args ...any) error {
	return PermanentError{Err: fmt.Errorf(format, args...)}
}

// IsPermanent reports whether retrying err is pointless: explicitly permanent
// errors, malformed JSON, rows that do not exist, and Postgres data or
// integrity-constraint violations (SQLSTATE classes 22 and 23).
func IsPermanent(err error) bool {
	var permanent PermanentError
	var syntax *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &permanent) || errors.As(err, &syntax) || errors.As(err, &typeErr) || errors.Is(err, pgx.ErrNoRows) {
		return true
	}
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (strings.HasPrefix(pgErr.Code, "22") || strings.HasPrefix(pgErr.Code, "23"))
}

func runWithReconnect(ctx context.Context, run func(context.Context) error, initialDelay, maxDelay time.Duration) error {
	for attempt := 1; ; attempt++ {
		err := run(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if err == nil {
			err = errors.New("consumer stopped unexpectedly")
		}
		delay := retryDelay(initialDelay, maxDelay, attempt)
		log.Printf("Kafka consumer stopped; reconnecting in %s: %v", delay, err)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
	}
}

type RetryOptions struct {
	// MaxAttempts bounds retries of transient failures. Zero (the default used
	// by Consume) retries until the handler succeeds or the context ends.
	MaxAttempts  int
	InitialDelay time.Duration
	MaxDelay     time.Duration
}

type dlqEnvelope struct {
	SourceTopic string    `json:"sourceTopic"`
	Attempts    int       `json:"attempts"`
	Error       string    `json:"error"`
	FailedAt    time.Time `json:"failedAt"`
	Payload     []byte    `json:"payload"`
}

// handleWithRetry runs handler until it succeeds, fails permanently, exhausts
// MaxAttempts, or ctx ends. It returns the final handler error (nil on
// success), the attempts made, and the wait error if cancelled while waiting.
func handleWithRetry(ctx context.Context, options RetryOptions, topic string, payload []byte,
	handler func(context.Context, []byte) error, wait func(context.Context, time.Duration) error) (int, error, error) {
	for attempt := 1; ; attempt++ {
		err := handler(ctx, payload)
		if err == nil {
			return attempt, nil, nil
		}
		if IsPermanent(err) {
			return attempt, err, nil
		}
		if options.MaxAttempts > 0 && attempt >= options.MaxAttempts {
			return attempt, err, nil
		}
		observability.RecordConsumerRetry()
		delay := retryDelay(options.InitialDelay, options.MaxDelay, attempt)
		log.Printf("consumer handler for %s failed (attempt %d); retrying in %s: %v", topic, attempt, delay, err)
		if waitErr := wait(ctx, delay); waitErr != nil {
			return attempt, err, waitErr
		}
	}
}

func sleepContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// ConsumeWithRetry processes at-least-once deliveries. Permanent failures (and
// transient ones that exhaust a non-zero MaxAttempts) are published to a
// topic-specific DLQ and the original message is committed.
func ConsumeWithRetry(ctx context.Context, brokers []string, topic, group string, options RetryOptions, handler func(context.Context, []byte) error) error {
	if options.InitialDelay <= 0 {
		options.InitialDelay = time.Second
	}
	if options.MaxDelay <= 0 {
		options.MaxDelay = 30 * time.Second
	}
	r := kafka.NewReader(kafka.ReaderConfig{Brokers: brokers, Topic: topic, GroupID: group, MinBytes: 1, MaxBytes: 10e6,
		// Offsets are committed asynchronously; a crash re-delivers at most
		// this window, which idempotent (inbox) handlers absorb.
		CommitInterval: time.Second,
		// MinBytes=1 makes the broker answer as soon as data arrives, so a
		// long MaxWait costs no latency; a short one only multiplies idle
		// fetch requests (measured: Kafka CPU 20%→85% at 500ms).
		MaxWait: 10 * time.Second, Dialer: newDialer()})
	defer r.Close()
	dlqTopic := topic + ".dlq"
	if err := ensureDLQTopic(ctx, brokers, dlqTopic); err != nil {
		return fmt.Errorf("ensure DLQ topic %q: %w", dlqTopic, err)
	}
	dlq := newWriter(brokers, dlqTopic)
	defer dlq.Close()
	for {
		message, err := r.FetchMessage(ctx)
		if err != nil {
			return err
		}
		started := time.Now()
		spanCtx, span := startConsumeSpan(ctx, topic, group, message)
		attempts, handlerErr, waitErr := handleWithRetry(spanCtx, options, topic, message.Value, handler, sleepContext)
		observability.RecordConsumed(group, started.Sub(message.Time), time.Since(started))
		endConsumeSpan(span, attempts, handlerErr)
		if waitErr != nil {
			return waitErr
		}
		if handlerErr != nil {
			if err := deadLetter(ctx, dlq, topic, message, attempts, handlerErr); err != nil {
				return err
			}
		}
		if err := r.CommitMessages(ctx, message); err != nil {
			return err
		}
	}
}

func ensureDLQTopic(ctx context.Context, brokers []string, topic string) error {
	if len(brokers) == 0 || brokers[0] == "" {
		return fmt.Errorf("Kafka broker list is empty")
	}
	replicationFactor := 1
	if raw := os.Getenv("KAFKA_DLQ_REPLICATION_FACTOR"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 {
			return fmt.Errorf("KAFKA_DLQ_REPLICATION_FACTOR must be a positive integer")
		}
		replicationFactor = parsed
	}
	conn, err := newDialer().DialContext(ctx, "tcp", brokers[0])
	if err != nil {
		return err
	}
	defer conn.Close()
	return conn.CreateTopics(kafka.TopicConfig{
		Topic:             topic,
		NumPartitions:     1,
		ReplicationFactor: replicationFactor,
	})
}

func retryDelay(initial, max time.Duration, attempt int) time.Duration {
	delay := initial
	for i := 1; i < attempt; i++ {
		delay *= 2
		if delay >= max {
			return max
		}
	}
	if delay > max {
		return max
	}
	return delay
}

// ReplayDLQ republishes original payloads from one DLQ back to their source
// topic and commits them from a dedicated replay consumer group.
func ReplayDLQ(ctx context.Context, brokers []string, dlqTopic string, limit int) (int, error) {
	if limit < 1 {
		return 0, fmt.Errorf("replay limit must be positive")
	}
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:        brokers,
		Topic:          dlqTopic,
		GroupID:        "dlq-replay-" + dlqTopic,
		MinBytes:       1,
		MaxBytes:       10e6,
		MaxWait:        time.Second,
		CommitInterval: 0,
		Dialer:         newDialer(),
	})
	defer reader.Close()
	replayed := 0
	for replayed < limit {
		fetchCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		message, err := reader.FetchMessage(fetchCtx)
		cancel()
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
				return replayed, nil
			}
			return replayed, err
		}
		var envelope dlqEnvelope
		if err := json.Unmarshal(message.Value, &envelope); err != nil {
			return replayed, fmt.Errorf("decode DLQ message at offset %d: %w", message.Offset, err)
		}
		if envelope.SourceTopic == "" || envelope.SourceTopic == dlqTopic || envelope.Payload == nil {
			return replayed, fmt.Errorf("invalid DLQ envelope at offset %d", message.Offset)
		}
		writer := newWriter(brokers, envelope.SourceTopic)
		err = writer.WriteMessages(ctx, kafka.Message{Key: message.Key, Value: envelope.Payload})
		closeErr := writer.Close()
		if err != nil {
			return replayed, err
		}
		if closeErr != nil {
			return replayed, closeErr
		}
		if err := reader.CommitMessages(ctx, message); err != nil {
			return replayed, err
		}
		replayed++
	}
	return replayed, nil
}
