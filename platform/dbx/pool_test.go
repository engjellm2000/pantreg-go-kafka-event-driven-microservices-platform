package dbx

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPingUsesConfiguredTimeout(t *testing.T) {
	err := pingWithTimeout(context.Background(), 20*time.Millisecond, func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("ping error = %v, want deadline exceeded", err)
	}
}

func TestPingRejectsNonPositiveTimeout(t *testing.T) {
	if err := pingWithTimeout(context.Background(), 0, func(context.Context) error { return nil }); err == nil {
		t.Fatal("expected non-positive ping timeout to fail")
	}
}

func TestPingTimeoutUsesConfiguredValueOrEnvironmentDefault(t *testing.T) {
	t.Setenv("DB_PING_TIMEOUT_SECONDS", "4")
	configured, err := pingTimeout(3 * time.Second)
	if err != nil || configured != 3*time.Second {
		t.Fatalf("configured ping timeout = %s, error %v; want 3s", configured, err)
	}
	fromEnvironment, err := pingTimeout(0)
	if err != nil || fromEnvironment != 4*time.Second {
		t.Fatalf("environment ping timeout = %s, error %v; want 4s", fromEnvironment, err)
	}
	t.Setenv("DB_PING_TIMEOUT_SECONDS", "invalid")
	if _, err := pingTimeout(0); err == nil {
		t.Fatal("expected invalid environment ping timeout to fail")
	}
}

func TestNewPoolUsesBoundedConfigurableConnectionLimits(t *testing.T) {
	t.Setenv("DB_POOL_MAX_CONNS", "7")
	t.Setenv("DB_POOL_MIN_CONNS", "2")
	t.Setenv("DB_CONNECT_TIMEOUT_SECONDS", "8")
	t.Setenv("DB_PING_TIMEOUT_SECONDS", "3")
	t.Setenv("DB_HEALTH_CHECK_SECONDS", "45")
	t.Setenv("DB_STATEMENT_TIMEOUT_SECONDS", "12")
	pool, err := NewPool(context.Background(), "postgres://localhost/shopclass?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if pool.Config().MaxConns != 7 || pool.Config().MinConns != 2 {
		t.Fatalf("pool limits = (%d, %d), want (7, 2)", pool.Config().MaxConns, pool.Config().MinConns)
	}
	if pool.Config().ConnConfig.ConnectTimeout != 8*time.Second {
		t.Fatalf("connect timeout = %s, want 8s", pool.Config().ConnConfig.ConnectTimeout)
	}
	if pool.Config().PingTimeout != 3*time.Second {
		t.Fatalf("ping timeout = %s, want 3s", pool.Config().PingTimeout)
	}
	if pool.Config().HealthCheckPeriod != 45*time.Second {
		t.Fatalf("health check period = %s, want 45s", pool.Config().HealthCheckPeriod)
	}
	if pool.Config().ConnConfig.RuntimeParams["statement_timeout"] != "12000" {
		t.Fatalf("statement timeout = %q, want 12000", pool.Config().ConnConfig.RuntimeParams["statement_timeout"])
	}
}

func TestNewPoolRejectsInvalidConnectionLimits(t *testing.T) {
	t.Setenv("DB_POOL_MAX_CONNS", "2")
	t.Setenv("DB_POOL_MIN_CONNS", "3")
	if _, err := NewPool(context.Background(), "postgres://localhost/shopclass?sslmode=disable"); err == nil {
		t.Fatal("expected min connections above max connections to fail")
	}
}

func TestNewPoolRejectsInvalidDatabaseTimeouts(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		value string
	}{
		{name: "connect", key: "DB_CONNECT_TIMEOUT_SECONDS", value: "0"},
		{name: "ping", key: "DB_PING_TIMEOUT_SECONDS", value: "-1"},
		{name: "health check", key: "DB_HEALTH_CHECK_SECONDS", value: "invalid"},
		{name: "statement", key: "DB_STATEMENT_TIMEOUT_SECONDS", value: "0"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv(test.key, test.value)
			if _, err := NewPool(context.Background(), "postgres://localhost/shopclass?sslmode=disable"); err == nil {
				t.Fatalf("expected %s to be rejected", test.key)
			}
		})
	}
}
