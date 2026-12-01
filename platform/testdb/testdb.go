// Package testdb gives integration tests a throwaway PostgreSQL database with
// a service's real migrations applied. Tests are skipped unless
// TEST_DATABASE_URL points at a server where the user may CREATE DATABASE.
package testdb

import (
	"context"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopclass/commerce/platform/ids"
	"github.com/shopclass/commerce/platform/migrate"
)

// New creates a database, applies migrations from dir in fsys (twice, to prove
// they are idempotent under the runner) and drops it when the test ends.
func New(t *testing.T, fsys fs.FS, dir string) *pgxpool.Pool {
	t.Helper()
	admin := os.Getenv("TEST_DATABASE_URL")
	if admin == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping database integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	root, err := pgxpool.New(ctx, admin)
	if err != nil {
		t.Fatalf("connect to TEST_DATABASE_URL: %v", err)
	}
	name := "it_" + ids.New()[:16]
	if _, err := root.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		root.Close()
		t.Fatalf("create test database: %v", err)
	}
	parsed, err := url.Parse(admin)
	if err != nil {
		t.Fatal(err)
	}
	parsed.Path = "/" + name
	pool, err := pgxpool.New(ctx, parsed.String())
	if err != nil {
		t.Fatalf("connect to test database: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		cleanup, done := context.WithTimeout(context.Background(), 30*time.Second)
		defer done()
		_, _ = root.Exec(cleanup, fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", name))
		root.Close()
	})
	for i := 0; i < 2; i++ {
		if err := migrate.Apply(ctx, pool, fsys, dir); err != nil {
			t.Fatalf("apply migrations (pass %d): %v", i+1, err)
		}
	}
	return pool
}
