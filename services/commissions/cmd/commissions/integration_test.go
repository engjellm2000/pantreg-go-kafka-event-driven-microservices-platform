//go:build integration

package main

import (
	"context"
	"testing"

	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/testdb"
)

func TestCommissionsAccrueOnlyWhenPaidAndReverseOnRefund(t *testing.T) {
	ctx := context.Background()
	s := &service{db: testdb.New(t, migrations, "migrations")}
	placed := contracts.Event[contracts.OrderPlacedData]{ID: "e1", Data: contracts.OrderPlacedData{OrderID: "o1", TotalMinor: 1000, Currency: "EUR",
		Lines: []contracts.OrderLineData{{ProductID: "p", Quantity: 1, UnitPriceMinor: 1000, MerchantID: "s1"}}}}
	if err := s.recordOrderLines(ctx, placed); err != nil {
		t.Fatal(err)
	}
	var state string
	_ = s.db.QueryRow(ctx, `SELECT state FROM commission_entries WHERE order_id='o1'`).Scan(&state)
	if state != "AWAITING_PAYMENT" {
		t.Fatalf("state before payment = %s", state)
	}
	if err := s.accrue(ctx, "e2", "c", "o1"); err != nil {
		t.Fatal(err)
	}
	refund := contracts.Event[contracts.PaymentRefundedData]{ID: "e3", Data: contracts.PaymentRefundedData{OrderID: "o1", AmountMinor: 500, RemainingMinor: 500}}
	if err := s.reverseForRefund(ctx, refund); err != nil {
		t.Fatal(err)
	}
	var reversed int64
	_ = s.db.QueryRow(ctx, `SELECT state,reversed_minor FROM commission_entries WHERE order_id='o1'`).Scan(&state, &reversed)
	if state != "ACCRUED" || reversed != 450 {
		t.Fatalf("state=%s reversed=%d; want ACCRUED/450", state, reversed)
	}
}
