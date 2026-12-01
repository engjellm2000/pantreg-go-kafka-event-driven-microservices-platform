//go:build integration

package main

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/testdb"
)

func balanceOf(t *testing.T, db *pgxpool.Pool, seller string) (available, pending int64) {
	t.Helper()
	if err := db.QueryRow(context.Background(), `SELECT available_minor,pending_minor FROM seller_balances
		WHERE seller_id=$1 AND currency='EUR'`, seller).Scan(&available, &pending); err != nil {
		t.Fatal(err)
	}
	return available, pending
}

func commission(id, entry string, payable int64) contracts.Event[contracts.CommissionData] {
	return contracts.Event[contracts.CommissionData]{ID: id, Type: contracts.CommissionCalculated,
		Data: contracts.CommissionData{EntryID: entry, OrderID: "o-" + entry, SellerID: "s1", PayableMinor: payable, Currency: "EUR"}}
}

func reversal(id, entry string, amount int64) contracts.Event[contracts.CommissionReversalData] {
	return contracts.Event[contracts.CommissionReversalData]{ID: id, Type: contracts.CommissionReversed,
		Data: contracts.CommissionReversalData{ReversalID: "rev-" + id, EntryID: entry, SellerID: "s1", AmountMinor: amount, Currency: "EUR"}}
}

func TestEarningsArePendingUntilReleasedAndReversalsClawBack(t *testing.T) {
	ctx := context.Background()
	s := &service{db: testdb.New(t, migrations, "migrations")}

	// Accrual with no hold: pending until the release job runs.
	for i := 0; i < 2; i++ { // redelivery credits once
		if err := s.creditPending(ctx, commission("c1", "e1", 900), 0); err != nil {
			t.Fatal(err)
		}
	}
	if available, pending := balanceOf(t, s.db, "s1"); available != 0 || pending != 900 {
		t.Fatalf("after accrual available=%d pending=%d; want 0/900", available, pending)
	}
	if released, err := s.releaseDue(ctx, 10); err != nil || released != 1 {
		t.Fatalf("released=%d err=%v", released, err)
	}
	if available, pending := balanceOf(t, s.db, "s1"); available != 900 || pending != 0 {
		t.Fatalf("after release available=%d pending=%d; want 900/0", available, pending)
	}

	// A refund after release is taken from available balance.
	if err := s.applyReversal(ctx, reversal("r1", "e1", 300)); err != nil {
		t.Fatal(err)
	}
	if available, _ := balanceOf(t, s.db, "s1"); available != 600 {
		t.Fatalf("after reversal available=%d; want 600", available)
	}

	// A refund inside the hold window is taken from pending, never paid out.
	if err := s.creditPending(ctx, commission("c2", "e2", 500), time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := s.applyReversal(ctx, reversal("r2", "e2", 500)); err != nil {
		t.Fatal(err)
	}
	if available, pending := balanceOf(t, s.db, "s1"); available != 600 || pending != 0 {
		t.Fatalf("after held reversal available=%d pending=%d; want 600/0", available, pending)
	}
	var remaining int64
	_ = s.db.QueryRow(ctx, `SELECT amount_minor FROM pending_releases WHERE entry_id='e2'`).Scan(&remaining)
	if remaining != 0 {
		t.Fatalf("pending release still holds %d", remaining)
	}

	var ledgerSum int64
	_ = s.db.QueryRow(ctx, `SELECT sum(amount_minor) FROM ledger_entries WHERE seller_id='s1' AND entry_type IN ('SALE_PAYABLE','REVERSAL')`).Scan(&ledgerSum)
	if ledgerSum != 600 {
		t.Fatalf("ledger sales minus reversals = %d; want 600 (matches balances)", ledgerSum)
	}
}
