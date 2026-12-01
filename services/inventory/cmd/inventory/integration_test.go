//go:build integration

package main

import (
	"context"
	"testing"

	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/testdb"
)

func TestStockModelNeverOversells(t *testing.T) {
	ctx := context.Background()
	s := &service{db: testdb.New(t, migrations, "migrations")}
	if _, status, msg := setOnHand(ctx, s.db, "p1", 10); msg != "" {
		t.Fatalf("set stock: %d %s", status, msg)
	}
	if _, ok, err := s.reserveLinesForOrder(ctx, "o1", []request{{OrderID: "o1", ProductID: "p1", Quantity: 3}}, "c"); err != nil || !ok {
		t.Fatalf("reserve: %v %v", ok, err)
	}
	if _, status, _ := setOnHand(ctx, s.db, "p1", 2); status != 409 {
		t.Fatalf("on-hand below reserved accepted (status %d)", status)
	}
	if err := s.releaseForCancelledOrder(ctx, "e1", "o1"); err != nil {
		t.Fatal(err)
	}
	var onHand, reserved, available int
	_ = s.db.QueryRow(ctx, `SELECT on_hand,reserved,available_quantity FROM stock WHERE product_id='p1'`).Scan(&onHand, &reserved, &available)
	if onHand != 10 || reserved != 0 || available != 10 {
		t.Fatalf("after release on_hand=%d reserved=%d available=%d; want 10/0/10", onHand, reserved, available)
	}
	if _, ok, _ := s.reserveLinesForOrder(ctx, "o2", []request{{OrderID: "o2", ProductID: "p1", Quantity: 11}}, "c"); ok {
		t.Fatal("reservation beyond available stock succeeded")
	}
	if _, _, err := s.reserveLinesForOrder(ctx, "o3", []request{{OrderID: "o3", ProductID: "p1", Quantity: 4}}, "c"); err != nil {
		t.Fatal(err)
	}
	_, _ = s.db.Exec(ctx, `UPDATE reservations SET status='CONFIRMED' WHERE order_id='o3'`)
	if err := s.commitDispatched(ctx, "e2", contracts.FulfilmentData{OrderID: "o3", Status: "DISPATCHED"}); err != nil {
		t.Fatal(err)
	}
	_ = s.db.QueryRow(ctx, `SELECT on_hand,reserved FROM stock WHERE product_id='p1'`).Scan(&onHand, &reserved)
	if onHand != 6 || reserved != 0 {
		t.Fatalf("after dispatch on_hand=%d reserved=%d; want 6/0", onHand, reserved)
	}
}
