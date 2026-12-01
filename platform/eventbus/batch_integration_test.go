//go:build integration

package eventbus

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"

	"github.com/segmentio/kafka-go"
	"github.com/shopclass/commerce/platform/testdb"
)

func TestRunBatchIsAllOrNothing(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t, fstest.MapFS{"m/001.sql": {Data: []byte(`CREATE TABLE seen(v TEXT PRIMARY KEY);`)}}, "m")
	handler := func(ctx context.Context, raw []byte) error {
		tx, err := Begin(ctx, db)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx) // no-op inside a batch
		if string(raw) == "boom" {
			return errors.New("handler failed")
		}
		if _, err := tx.Exec(ctx, `INSERT INTO seen(v) VALUES($1)`, string(raw)); err != nil {
			return err
		}
		return tx.Commit(ctx) // no-op inside a batch
	}
	count := func() int {
		var n int
		if err := db.QueryRow(ctx, `SELECT count(*) FROM seen`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	if err := runBatch(ctx, db, "t", "g", []kafka.Message{{Value: []byte("a")}, {Value: []byte("b")}, {Value: []byte("boom")}}, handler); err == nil {
		t.Fatal("batch with a failing message reported success")
	}
	if n := count(); n != 0 {
		t.Fatalf("failed batch left %d rows; want 0 (all or nothing)", n)
	}
	if err := runBatch(ctx, db, "t", "g", []kafka.Message{{Value: []byte("a")}, {Value: []byte("b")}}, handler); err != nil {
		t.Fatal(err)
	}
	if n := count(); n != 2 {
		t.Fatalf("rows after good batch = %d; want 2", n)
	}
	// Outside a batch, Begin opens a real transaction that commits on its own.
	if err := handler(ctx, []byte("c")); err != nil {
		t.Fatal(err)
	}
	if n := count(); n != 3 {
		t.Fatalf("rows after standalone handler = %d; want 3", n)
	}
	// A duplicate inside a batch aborts the transaction; the whole batch fails.
	if err := runBatch(ctx, db, "t", "g", []kafka.Message{{Value: []byte("d")}, {Value: []byte("a")}}, handler); err == nil {
		t.Fatal("batch with a constraint violation reported success")
	}
	if n := count(); n != 3 {
		t.Fatalf("rows after aborted batch = %d; want 3", n)
	}
}
