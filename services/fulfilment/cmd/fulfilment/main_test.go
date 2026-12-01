package main

import (
	"errors"
	"github.com/shopclass/commerce/contracts"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestReturnCursorRoundTrip(t *testing.T) {
	createdAt := time.Date(2026, 11, 26, 20, 0, 0, 123456789, time.FixedZone("test", 3600))
	cursor := encodeReturnCursor(createdAt, "return-123")
	parsed, err := parseReturnCursor(cursor)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.ID != "return-123" || !parsed.CreatedAt.Equal(createdAt) {
		t.Fatalf("parsed cursor = %+v, want return-123 at %s", parsed, createdAt)
	}
}

func TestReturnCursorRejectsInvalidPayload(t *testing.T) {
	if _, err := parseReturnCursor("not-base64"); err == nil {
		t.Fatal("invalid base64 cursor was accepted")
	}
	cursor := encodeReturnCursor(time.Now().UTC(), "")
	if _, err := parseReturnCursor(cursor); err == nil {
		t.Fatal("cursor with empty return ID was accepted")
	}
}

func TestFulfilmentLookupError(t *testing.T) {
	tests := []struct {
		name        string
		err         error
		wantStatus  int
		wantMessage string
	}{
		{"missing fulfilment", pgx.ErrNoRows, http.StatusNotFound, "fulfilment not found"},
		{"database failure", errors.New("connection refused"), http.StatusServiceUnavailable, "database unavailable"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			status, message := fulfilmentLookupError(test.err)
			if status != test.wantStatus || message != test.wantMessage {
				t.Fatalf("fulfilmentLookupError() = (%d, %q); want (%d, %q)",
					status, message, test.wantStatus, test.wantMessage)
			}
		})
	}
}

func TestValidFulfilmentTransition(t *testing.T) {
	tests := []struct {
		current string
		next    string
		want    bool
	}{
		{"READY", "DISPATCHED", true},
		{"DISPATCHED", "IN_TRANSIT", true},
		{"DISPATCHED", "DELIVERED", true},
		{"IN_TRANSIT", "DELIVERED", true},
		{"READY", "READY", false},
		{"AWAITING_PAYMENT", "READY", false},
		{"AWAITING_PAYMENT", "DISPATCHED", false},
		{"DISPATCHED", "READY", false},
		{"IN_TRANSIT", "DISPATCHED", false},
		{"DELIVERED", "IN_TRANSIT", false},
		{"CANCELLED", "READY", false},
		{"READY", "CANCELLED", false},
		{"UNKNOWN", "READY", false},
	}
	for _, test := range tests {
		t.Run(test.current+" to "+test.next, func(t *testing.T) {
			if got := validFulfilmentTransition(test.current, test.next); got != test.want {
				t.Fatalf("validFulfilmentTransition(%q, %q) = %t, want %t",
					test.current, test.next, got, test.want)
			}
		})
	}
}

func TestParseOrderIDs(t *testing.T) {
	ids, err := parseOrderIDs([]string{" order-1 ", "order-2", "order-1"})
	if err != nil {
		t.Fatalf("parseOrderIDs() error = %v", err)
	}
	if len(ids) != 2 || ids[0] != "order-1" || ids[1] != "order-2" {
		t.Fatalf("parseOrderIDs() = %#v; want two unique trimmed IDs", ids)
	}
}

func TestParseOrderIDsBounds(t *testing.T) {
	if _, err := parseOrderIDs(make([]string, 51)); err == nil {
		t.Fatal("parseOrderIDs() accepted more than 50 IDs")
	}
	if _, err := parseOrderIDs([]string{""}); err == nil {
		t.Fatal("parseOrderIDs() accepted an empty ID")
	}
	if _, err := parseOrderIDs([]string{strings.Repeat("x", 129)}); err == nil {
		t.Fatal("parseOrderIDs() accepted an oversized ID")
	}
}

func TestNormalizedReturnReason(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"damaged", "DAMAGED"},
		{" WRONG_ITEM ", "WRONG_ITEM"},
		{"not_as_described", "NOT_AS_DESCRIBED"},
		{"changed_mind", "CHANGED_MIND"},
		{"other", "OTHER"},
		{"refund_me", ""},
		{"", ""},
	}
	for _, test := range tests {
		if got := normalizedReturnReason(test.input); got != test.want {
			t.Errorf("normalizedReturnReason(%q) = %q, want %q", test.input, got, test.want)
		}
	}
}

func TestSplitBySellerGroupsLinesPerSeller(t *testing.T) {
	groups := splitBySeller([]contracts.OrderLineData{
		{ProductID: "a", Quantity: 1, MerchantID: "seller-2", MerchantName: "Two"},
		{ProductID: "b", Quantity: 2},
		{ProductID: "c", Quantity: 1, MerchantID: "seller-2", MerchantName: "Two"},
	})
	if len(groups) != 2 || groups[0].SellerID != "seller-2" || len(groups[0].Lines) != 2 ||
		groups[1].SellerID != "shopclass" || groups[1].SellerName != "ShopClass" {
		t.Fatalf("unexpected shipments %+v", groups)
	}
}

func TestSummarizeReportsLeastAdvancedActiveShipment(t *testing.T) {
	rows := []shipmentRow{
		{sellerShipment: sellerShipment{ID: "1", OrderID: "o", Status: "DELIVERED"}},
		{sellerShipment: sellerShipment{ID: "2", OrderID: "o", Status: "DISPATCHED"}},
		{sellerShipment: sellerShipment{ID: "3", OrderID: "o", Status: "CANCELLED"}},
	}
	summary := summarize(rows)
	if len(summary) != 1 || summary[0].Status != "DISPATCHED" || summary[0].ID != "2" || len(summary[0].Shipments) != 3 {
		t.Fatalf("unexpected summary %+v", summary)
	}
}
