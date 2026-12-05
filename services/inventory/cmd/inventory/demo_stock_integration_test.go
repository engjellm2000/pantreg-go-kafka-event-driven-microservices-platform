//go:build integration

package main

import (
	"context"
	"testing"

	"github.com/shopclass/commerce/platform/testdb"
)

func TestDemoStockFillsOnlyMissingRows(t *testing.T) {
	ctx := context.Background()
	s := &service{db: testdb.New(t, migrations, "migrations")}
	// A seller sold one demo product out; that count must survive restarts.
	soldOut := demoProductIDs[0]
	if _, err := s.db.Exec(ctx, `INSERT INTO stock(product_id,on_hand,reserved) VALUES($1,0,0)`, soldOut); err != nil {
		t.Fatal(err)
	}
	for run := 0; run < 2; run++ {
		if err := seedDemoStock(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	var stocked, onHandSoldOut int
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM stock WHERE on_hand=$1`, demoStock).Scan(&stocked); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow(ctx, `SELECT on_hand FROM stock WHERE product_id=$1`, soldOut).Scan(&onHandSoldOut); err != nil {
		t.Fatal(err)
	}
	if stocked != len(demoProductIDs)-1 || onHandSoldOut != 0 {
		t.Fatalf("stocked %d of %d, sold-out product has %d; want every other demo product at %d and the sold-out one kept at 0",
			stocked, len(demoProductIDs)-1, onHandSoldOut, demoStock)
	}
}
