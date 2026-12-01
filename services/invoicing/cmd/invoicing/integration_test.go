//go:build integration

package main

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/testdb"
)

func placedOrder(orderID string) contracts.OrderPlacedData {
	return contracts.OrderPlacedData{
		OrderID: orderID, CustomerID: "c1", TotalMinor: 3700, Currency: "EUR",
		Contact:  contracts.ContactData{Name: "Ardit Krasniqi", Email: "ardit@example.test", Phone: "+383"},
		Delivery: contracts.DeliveryAddressData{Address: "Rruga 1", City: "Prishtine"},
		Lines: []contracts.OrderLineData{
			{ProductID: "p1", Name: "Jacket", Quantity: 1, UnitPriceMinor: 2400, MerchantID: "s1", MerchantName: "Seller One", VATRateBps: 1800, VATMinor: 366},
			{ProductID: "p2", Name: "Mug", Quantity: 1, UnitPriceMinor: 1000, VATRateBps: 1800, VATMinor: 153},
		},
		Breakdown: &contracts.PriceBreakdownData{SubtotalMinor: 3400, ShippingMinor: 300,
			Shipping: []contracts.ShippingLineData{{MerchantID: "s1", FeeMinor: 300, VATMinor: 46}}},
	}
}

func inTx(t *testing.T, a *app, fn func(pgx.Tx) error) {
	t.Helper()
	ctx := context.Background()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err := fn(tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

func placeAndPay(t *testing.T, a *app, orderID string) {
	t.Helper()
	ctx := context.Background()
	inTx(t, a, func(tx pgx.Tx) error {
		if err := createDrafts(ctx, tx, placedOrder(orderID)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO captured_payments(order_id,payment_id,provider_reference) VALUES($1,'pay','ref')`, orderID); err != nil {
			return err
		}
		return issueDraftsForOrder(ctx, tx, orderID, "corr")
	})
}

func TestInvoicesPerIssuerSequentialNumbersAndCreditNotes(t *testing.T) {
	ctx := context.Background()
	t.Setenv("APP_PUBLIC_URL", "https://shop.example")
	a := &app{db: testdb.New(t, migrations, "migrations")}
	if _, err := a.db.Exec(ctx, `INSERT INTO seller_profiles(seller_id,store_name,legal_name,tax_number,business_address)
		VALUES('s1','Seller One','Seller One LLC','810000001','Rruga 2, Prizren')`); err != nil {
		t.Fatal(err)
	}
	placeAndPay(t, a, "o1")
	placeAndPay(t, a, "o2")
	year := time.Now().UTC().Year()

	type invoiceRow struct {
		issuer, number, legalName string
		total, vat                int64
	}
	readInvoices := func(orderID, kind string) []invoiceRow {
		rows, err := a.db.Query(ctx, `SELECT issuer_id,invoice_number,issuer_legal_name,total_minor,vat_minor FROM invoices
			WHERE order_id=$1 AND document_type=$2 AND status='ISSUED' ORDER BY issuer_id`, orderID, kind)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := []invoiceRow{}
		for rows.Next() {
			var row invoiceRow
			if err := rows.Scan(&row.issuer, &row.number, &row.legalName, &row.total, &row.vat); err != nil {
				t.Fatal(err)
			}
			out = append(out, row)
		}
		return out
	}

	first := readInvoices("o1", "INVOICE")
	if len(first) != 2 {
		t.Fatalf("order o1 invoices = %+v; want one per issuer", first)
	}
	seller, platform := first[0], first[1]
	if seller.issuer != "s1" || seller.total != 2700 || seller.vat != 412 || seller.legalName != "Seller One LLC" ||
		seller.number != fmt.Sprintf("SC-S1-%d-000001", year) {
		t.Fatalf("seller invoice = %+v", seller)
	}
	if platform.issuer != "shopclass" || platform.total != 1000 || platform.number != fmt.Sprintf("SC-%d-000001", year) {
		t.Fatalf("platform invoice = %+v", platform)
	}
	if second := readInvoices("o2", "INVOICE"); second[0].number != fmt.Sprintf("SC-S1-%d-000002", year) ||
		second[1].number != fmt.Sprintf("SC-%d-000002", year) {
		t.Fatalf("second order numbers = %+v; want the next numbers in each series", second)
	}

	refund := contracts.PaymentRefundedData{OrderID: "o1", AmountMinor: 3700, RemainingMinor: 0, RefundReference: "refund-1", Currency: "EUR"}
	for i := 0; i < 2; i++ { // replaying the same refund creates no extra credit notes
		inTx(t, a, func(tx pgx.Tx) error { return creditForRefund(ctx, tx, refund, "corr") })
	}
	credits := readInvoices("o1", "CREDIT_NOTE")
	if len(credits) != 2 || credits[0].total != 2700 || credits[1].total != 1000 ||
		credits[0].number != fmt.Sprintf("SC-S1-CN-%d-000001", year) {
		t.Fatalf("credit notes = %+v", credits)
	}
	var emails int
	_ = a.db.QueryRow(ctx, `SELECT count(*) FROM outbox WHERE topic='commerce.notifications.v1'`).Scan(&emails)
	if emails != 4 { // one invoice email per order, one per credit note
		t.Fatalf("queued emails = %d; want 4", emails)
	}
}

func TestUnpaidDraftsAreNotIssued(t *testing.T) {
	ctx := context.Background()
	t.Setenv("APP_PUBLIC_URL", "https://shop.example")
	a := &app{db: testdb.New(t, migrations, "migrations")}
	inTx(t, a, func(tx pgx.Tx) error {
		if err := createDrafts(ctx, tx, placedOrder("o3")); err != nil {
			return err
		}
		return issueDraftsForOrder(ctx, tx, "o3", "corr")
	})
	var issued, drafts int
	_ = a.db.QueryRow(ctx, `SELECT count(*) FILTER (WHERE status='ISSUED'), count(*) FILTER (WHERE status='DRAFT') FROM invoices WHERE order_id='o3'`).Scan(&issued, &drafts)
	if issued != 0 || drafts != 2 {
		t.Fatalf("issued=%d drafts=%d; unpaid orders must stay draft", issued, drafts)
	}
}
