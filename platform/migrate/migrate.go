// Package migrate applies versioned SQL migrations exactly once.
//
// Each service embeds its migrations directory. Files are applied in lexical
// order (001_..., 002_...), each in its own transaction, and recorded in
// schema_migrations. A session-level advisory lock serialises concurrent
// replicas, so only one pod migrates while the others wait.
//
// Rules for new migrations: never edit a file that has shipped; add a new one.
// Prefer expand/contract changes (add nullable column, backfill, then
// constrain) so old and new service versions can run side by side.
package migrate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"log"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const lockKey = "shopclass:schema_migrations"

// Apply runs every *.sql file in dir of fsys that has not been applied yet.
func Apply(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS, dir string) error {
	files, err := fs.Glob(fsys, dir+"/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(files)
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire migration connection: %w", err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(hashtext($1))`, lockKey); err != nil {
		return fmt.Errorf("acquire migration lock: %w", err)
	}
	defer func() {
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock(hashtext($1))`, lockKey)
	}()
	if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version TEXT PRIMARY KEY,
		checksum TEXT NOT NULL,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}
	for _, file := range files {
		content, err := fs.ReadFile(fsys, file)
		if err != nil {
			return err
		}
		version := strings.TrimSuffix(file[strings.LastIndex(file, "/")+1:], ".sql")
		sum := sha256.Sum256(content)
		checksum := hex.EncodeToString(sum[:])
		var applied string
		err = conn.QueryRow(ctx, `SELECT checksum FROM schema_migrations WHERE version=$1`, version).Scan(&applied)
		if err == nil {
			if applied != checksum {
				log.Printf("migration %s changed after it was applied; shipped migrations must not be edited", version)
			}
			continue
		}
		if err != pgx.ErrNoRows {
			return err
		}
		if err := applyOne(ctx, conn.Conn(), version, checksum, string(content)); err != nil {
			return err
		}
		log.Printf("applied migration %s", version)
	}
	return nil
}

func applyOne(ctx context.Context, conn *pgx.Conn, version, checksum, sql string) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, sql); err != nil {
		return fmt.Errorf("migration %s: %w", version, err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations(version,checksum) VALUES($1,$2)`, version, checksum); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
