package dbx

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultMaxConns          = 20
	defaultMinConns          = 0
	defaultConnectTimeout    = 5 * time.Second
	defaultPingTimeout       = 2 * time.Second
	defaultHealthCheckPeriod = 30 * time.Second
	defaultStatementTimeout  = 30 * time.Second
)

func NewPool(ctx context.Context, connectionString string) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(connectionString)
	if err != nil {
		return nil, fmt.Errorf("parse database config: %w", err)
	}
	config.MaxConns, err = envConnLimit("DB_POOL_MAX_CONNS", defaultMaxConns)
	if err != nil {
		return nil, err
	}
	config.MinConns, err = envConnLimit("DB_POOL_MIN_CONNS", defaultMinConns)
	if err != nil {
		return nil, err
	}
	if config.MinConns > config.MaxConns {
		return nil, fmt.Errorf("DB_POOL_MIN_CONNS cannot exceed DB_POOL_MAX_CONNS")
	}
	config.ConnConfig.ConnectTimeout, err = envDuration("DB_CONNECT_TIMEOUT_SECONDS", defaultConnectTimeout)
	if err != nil {
		return nil, err
	}
	config.PingTimeout, err = envDuration("DB_PING_TIMEOUT_SECONDS", defaultPingTimeout)
	if err != nil {
		return nil, err
	}
	config.HealthCheckPeriod, err = envDuration("DB_HEALTH_CHECK_SECONDS", defaultHealthCheckPeriod)
	if err != nil {
		return nil, err
	}
	statementTimeout, err := envDuration("DB_STATEMENT_TIMEOUT_SECONDS", defaultStatementTimeout)
	if err != nil {
		return nil, err
	}
	if config.ConnConfig.RuntimeParams == nil {
		config.ConnConfig.RuntimeParams = make(map[string]string)
	}
	config.ConnConfig.RuntimeParams["statement_timeout"] = strconv.FormatInt(statementTimeout.Milliseconds(), 10)
	config.ConnConfig.Tracer = queryTracer{}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}
	return pool, nil
}

func Ping(ctx context.Context, pool *pgxpool.Pool) error {
	timeout, err := pingTimeout(pool.Config().PingTimeout)
	if err != nil {
		return err
	}
	return pingWithTimeout(ctx, timeout, pool.Ping)
}

func pingTimeout(configured time.Duration) (time.Duration, error) {
	if configured > 0 {
		return configured, nil
	}
	return envDuration("DB_PING_TIMEOUT_SECONDS", defaultPingTimeout)
}

func pingWithTimeout(ctx context.Context, timeout time.Duration, ping func(context.Context) error) error {
	if timeout <= 0 {
		return fmt.Errorf("database ping timeout must be positive")
	}
	pingCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return ping(pingCtx)
}

func envDuration(name string, fallback time.Duration) (time.Duration, error) {
	value := os.Getenv(name)
	if value == "" {
		return fallback, nil
	}
	seconds, err := strconv.ParseInt(value, 10, 32)
	if err != nil || seconds <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return time.Duration(seconds) * time.Second, nil
}

func envConnLimit(name string, fallback int32) (int32, error) {
	value := os.Getenv(name)
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseInt(value, 10, 32)
	if err != nil || parsed < 0 || (name == "DB_POOL_MAX_CONNS" && parsed == 0) {
		return 0, fmt.Errorf("%s must be a non-negative integer (and greater than zero for max connections)", name)
	}
	return int32(parsed), nil
}
