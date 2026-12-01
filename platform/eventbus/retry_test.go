package eventbus

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func noWait(context.Context, time.Duration) error { return nil }

func TestTransientErrorsAreRetriedUntilSuccess(t *testing.T) {
	calls := 0
	attempts, err, waitErr := handleWithRetry(context.Background(), RetryOptions{InitialDelay: time.Millisecond, MaxDelay: time.Millisecond},
		"orders", nil, func(context.Context, []byte) error {
			calls++
			if calls < 12 {
				return errors.New("database unavailable")
			}
			return nil
		}, noWait)
	if err != nil || waitErr != nil || attempts != 12 {
		t.Fatalf("attempts=%d err=%v wait=%v; want success after 12 attempts", attempts, err, waitErr)
	}
}

func TestPermanentAndMalformedErrorsAreNotRetried(t *testing.T) {
	var syntaxErr error = json.Unmarshal([]byte("{"), &struct{}{})
	for _, failure := range []error{Permanentf("order %s is invalid", "x"), syntaxErr} {
		calls := 0
		attempts, err, _ := handleWithRetry(context.Background(), RetryOptions{}, "orders", nil,
			func(context.Context, []byte) error { calls++; return failure }, noWait)
		if err == nil || attempts != 1 || calls != 1 {
			t.Fatalf("%v: attempts=%d calls=%d; want one attempt then DLQ", failure, attempts, calls)
		}
	}
}

func TestMaxAttemptsBoundsTransientRetries(t *testing.T) {
	attempts, err, _ := handleWithRetry(context.Background(), RetryOptions{MaxAttempts: 3}, "orders", nil,
		func(context.Context, []byte) error { return errors.New("down") }, noWait)
	if err == nil || attempts != 3 {
		t.Fatalf("attempts=%d err=%v; want 3 then DLQ", attempts, err)
	}
}

func TestCancellationStopsRetries(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, waitErr := handleWithRetry(ctx, RetryOptions{InitialDelay: time.Hour, MaxDelay: time.Hour}, "orders", nil,
		func(context.Context, []byte) error { return errors.New("down") }, sleepContext)
	if !errors.Is(waitErr, context.Canceled) {
		t.Fatalf("wait error = %v, want context.Canceled", waitErr)
	}
}

func TestKafkaSecurityRequiresTLSForSASL(t *testing.T) {
	t.Setenv("KAFKA_TLS", "")
	t.Setenv("KAFKA_SASL_MECHANISM", "SCRAM-SHA-512")
	t.Setenv("KAFKA_SASL_USERNAME", "u")
	t.Setenv("KAFKA_SASL_PASSWORD", "p")
	if _, err := loadSecurity(); err == nil {
		t.Fatal("SASL without TLS must be rejected")
	}
	t.Setenv("KAFKA_TLS", "true")
	sec, err := loadSecurity()
	if err != nil || sec.tls == nil || sec.sasl == nil {
		t.Fatalf("TLS+SCRAM config = %+v, %v", sec, err)
	}
}
