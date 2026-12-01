package main

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopclass/commerce/contracts"
)

func TestInvoiceCursorRoundTrip(t *testing.T) {
	createdAt := time.Date(2026, 11, 26, 20, 0, 0, 123456789, time.FixedZone("test", 3600))
	cursor := encodeInvoiceCursor(createdAt, "invoice-123")
	parsed, err := parseInvoiceCursor(cursor)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.ID != "invoice-123" || !parsed.CreatedAt.Equal(createdAt) {
		t.Fatalf("parsed cursor = %+v, want invoice-123 at %s", parsed, createdAt)
	}
}

func TestInvoiceCursorRejectsInvalidPayload(t *testing.T) {
	if _, err := parseInvoiceCursor("not-base64"); err == nil {
		t.Fatal("invalid base64 cursor was accepted")
	}
	cursor := encodeInvoiceCursor(time.Now().UTC(), "")
	if _, err := parseInvoiceCursor(cursor); err == nil {
		t.Fatal("cursor with empty invoice ID was accepted")
	}
}

func TestInvoiceLookupError(t *testing.T) {
	tests := []struct {
		name        string
		err         error
		wantStatus  int
		wantMessage string
	}{
		{"missing invoice", pgx.ErrNoRows, http.StatusNotFound, "invoice not found"},
		{"database failure", errors.New("connection refused"), http.StatusServiceUnavailable, "database unavailable"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			status, message := invoiceLookupError(test.err)
			if status != test.wantStatus || message != test.wantMessage {
				t.Fatalf("invoiceLookupError() = (%d, %q); want (%d, %q)",
					status, message, test.wantStatus, test.wantMessage)
			}
		})
	}
}

func TestValidOrder(t *testing.T) {
	valid := contracts.OrderPlacedData{
		OrderID: "order-1", CustomerID: "customer-1", TotalMinor: 1200, Currency: "EUR",
		Lines: []contracts.OrderLineData{{ProductID: "product-1", Quantity: 2, UnitPriceMinor: 600}},
	}
	if !validOrder(valid) {
		t.Fatal("valid order rejected")
	}
	valid.Lines[0].Quantity = 0
	if validOrder(valid) {
		t.Fatal("invalid line accepted")
	}
}

func TestOrderPlacedDataCarriesContactSnapshot(t *testing.T) {
	event := contracts.OrderPlacedData{Contact: contracts.ContactData{Email: "customer@example.test"}}
	if event.Contact.Email != "customer@example.test" {
		t.Fatal("contact email snapshot was not retained")
	}
}

func TestRenderDocumentPDF(t *testing.T) {
	pdf := renderDocumentPDF(document{
		Type: "INVOICE", Number: "SC-2026-000001", OrderID: "order-1", Currency: "EUR", TotalMinor: 1250, VATMinor: 191,
		Issuer: issuer{Name: "ShopClass", LegalName: "ShopClass SH.P.K."}, BuyerName: "Ardit Krasniqi",
		IssuedAt: time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC), FiscalStatus: "NOT_FISCALIZED",
		Lines: []draftLine{{ProductID: "product-1", Description: "Çantë lëkure", Quantity: 2, UnitMinor: 625, VATRateBps: 1800, VATMinor: 191, NetMinor: 1250}},
	})
	text := string(pdf)
	for _, want := range []string{"%PDF-1.4", "SC-2026-000001", "Cante lekure", "TVSH / VAT 18%", "EUR 12.50", "not fiscalized", "%%EOF"} {
		if !strings.Contains(text, want) {
			t.Fatalf("PDF does not contain %q", want)
		}
	}
}

func TestFormatNumberIsPerIssuerAndSeries(t *testing.T) {
	if got := formatNumber("shopclass", "INV", 2026, 42); got != "SC-2026-000042" {
		t.Fatalf("platform number = %s", got)
	}
	if got := formatNumber("1a2b3c4d5e6f", "CN", 2026, 7); got != "SC-1A2B3C4D-CN-2026-000007" {
		t.Fatalf("seller credit note number = %s", got)
	}
}

func TestBuildDraftsSplitsPerIssuerWithShipping(t *testing.T) {
	drafts := buildDrafts(contracts.OrderPlacedData{
		Lines: []contracts.OrderLineData{
			{ProductID: "a", Name: "A", Quantity: 1, UnitPriceMinor: 1180, MerchantID: "seller-1", VATRateBps: 1800, VATMinor: 180},
			{ProductID: "b", Quantity: 2, UnitPriceMinor: 500, VATRateBps: 800, VATMinor: 74},
		},
		Breakdown: &contracts.PriceBreakdownData{Shipping: []contracts.ShippingLineData{{MerchantID: "seller-1", FeeMinor: 300, VATMinor: 46}}},
	})
	if len(drafts) != 2 || drafts["seller-1"] == nil || drafts["shopclass"] == nil {
		t.Fatalf("drafts = %+v", drafts)
	}
	total, vat := drafts["seller-1"].totals()
	if total != 1480 || vat != 226 || len(drafts["seller-1"].Lines) != 2 {
		t.Fatalf("seller draft total/vat = %d/%d", total, vat)
	}
	if total, _ := drafts["shopclass"].totals(); total != 1000 {
		t.Fatalf("platform draft total = %d", total)
	}
}

func TestAllocateCredit(t *testing.T) {
	invoices := []creditable{{total: 3000}, {total: 1000}}
	if got := allocateCredit(2000, false, invoices, 4000); got[0] != 1500 || got[1] != 500 {
		t.Fatalf("partial allocation = %v", got)
	}
	if got := allocateCredit(4000, true, []creditable{{total: 3000, credited: 1500}, {total: 1000}}, 4000); got[0] != 1500 || got[1] != 1000 {
		t.Fatalf("full allocation = %v", got)
	}
	if got := allocateCredit(5000, false, []creditable{{total: 1000}}, 1000); got[0] != 1000 {
		t.Fatalf("credit must not exceed invoice total: %v", got)
	}
}

func TestOrderLinesAvoidsInvalidLegacyDivision(t *testing.T) {
	if lines := orderLines(contracts.OrderPlacedData{Quantity: 0}); len(lines) != 0 {
		t.Fatalf("got %d lines, want none", len(lines))
	}
}
