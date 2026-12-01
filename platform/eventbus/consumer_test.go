package eventbus

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestRetryDelayIsBounded(t *testing.T) {
	initial := time.Second
	maxDelay := 5 * time.Second
	if got := retryDelay(initial, maxDelay, 1); got != time.Second {
		t.Fatalf("first delay = %v, want 1s", got)
	}
	if got := retryDelay(initial, maxDelay, 4); got != 5*time.Second {
		t.Fatalf("bounded delay = %v, want 5s", got)
	}
}

func TestOutboxBatchTimeoutIsBounded(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), outboxBatchTimeout)
	defer cancel()
	deadline, ok := ctx.Deadline()
	remaining := time.Until(deadline)
	if !ok || remaining <= 0 || remaining > outboxBatchTimeout {
		t.Fatalf("outbox batch deadline remaining = %s, has deadline = %v", remaining, ok)
	}
}

func TestDLQEnvelopePreservesMalformedPayload(t *testing.T) {
	payload := []byte{0xff, '{', 'x'}
	raw, err := json.Marshal(dlqEnvelope{SourceTopic: "orders", Payload: payload})
	if err != nil {
		t.Fatal(err)
	}
	var decoded dlqEnvelope
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if string(decoded.Payload) != string(payload) {
		t.Fatalf("payload changed during DLQ round trip: got %v, want %v", decoded.Payload, payload)
	}
}

func TestRunWithReconnectRetriesFailuresUntilCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var attempts atomic.Int32

	err := runWithReconnect(ctx, func(context.Context) error {
		if attempts.Add(1) == 3 {
			cancel()
		}
		return errors.New("broker unavailable")
	}, time.Millisecond, 2*time.Millisecond)
	if err != nil {
		t.Fatalf("runWithReconnect returned an error after cancellation: %v", err)
	}
	if got := attempts.Load(); got != 3 {
		t.Fatalf("consumer attempts = %d, want 3", got)
	}
}

func TestRunOutboxRelayBacksOffAndStopsAfterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var attempts atomic.Int32
	var firstAttempt time.Time

	done := make(chan struct{})
	go func() {
		runOutboxRelay(ctx, func(context.Context) (int, error) {
			switch attempts.Add(1) {
			case 1:
				firstAttempt = time.Now()
				return 0, errors.New("broker unavailable")
			case 2:
				if elapsed := time.Since(firstAttempt); elapsed < 5*time.Millisecond {
					t.Errorf("relay retried too quickly after failure: %s", elapsed)
				}
				cancel()
				return 0, errors.New("broker unavailable")
			default:
				t.Error("relay continued after context cancellation")
				return 0, nil
			}
		}, nil, time.Millisecond, 10*time.Millisecond, 20*time.Millisecond)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("relay did not stop after cancellation")
	}
	if got := attempts.Load(); got != 2 {
		t.Fatalf("relay attempts = %d, want 2", got)
	}
}

func TestRunOutboxRelayWakesOnNotifyAndDrainsFullBatches(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	wake := make(chan struct{}, 1)
	var calls atomic.Int32
	done := make(chan struct{})
	go func() {
		runOutboxRelay(ctx, func(context.Context) (int, error) {
			switch calls.Add(1) {
			case 1:
				return outboxBatchSize, nil // full: must re-run immediately
			case 2:
				return 0, nil // idle: waits for wake (poll is an hour)
			default:
				cancel()
				return 0, nil
			}
		}, wake, time.Hour, time.Millisecond, time.Millisecond)
		close(done)
	}()
	deadline := time.Now().Add(time.Second)
	for calls.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if calls.Load() != 2 {
		t.Fatalf("relay did not drain a full batch immediately (calls=%d)", calls.Load())
	}
	wake <- struct{}{}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("relay did not wake on notification")
	}
}
