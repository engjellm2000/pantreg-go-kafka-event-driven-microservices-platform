package main

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestOrderCursorRoundTrip(t *testing.T) {
	createdAt := time.Date(2026, 11, 26, 19, 30, 0, 123456789, time.FixedZone("test", 3600))
	cursor := encodeOrderCursor(createdAt, "order-123")
	parsed, err := parseOrderCursor(cursor)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.ID != "order-123" || !parsed.CreatedAt.Equal(createdAt) {
		t.Fatalf("parsed cursor = %+v, want order-123 at %s", parsed, createdAt)
	}
}

func TestOrderCursorRejectsInvalidPayload(t *testing.T) {
	if _, err := parseOrderCursor("not-base64"); err == nil {
		t.Fatal("invalid base64 cursor was accepted")
	}
	cursor := encodeOrderCursor(time.Now().UTC(), "")
	if _, err := parseOrderCursor(cursor); err == nil {
		t.Fatal("cursor with empty order ID was accepted")
	}
}

func TestOrderLookupError(t *testing.T) {
	tests := []struct {
		name        string
		err         error
		wantStatus  int
		wantMessage string
	}{
		{"missing order", pgx.ErrNoRows, http.StatusNotFound, "order not found"},
		{"database failure", errors.New("connection refused"), http.StatusServiceUnavailable, "database unavailable"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			status, message := orderLookupError(test.err)
			if status != test.wantStatus || message != test.wantMessage {
				t.Fatalf("orderLookupError() = (%d, %q); want (%d, %q)",
					status, message, test.wantStatus, test.wantMessage)
			}
		})
	}
}

func TestCanCustomerCancel(t *testing.T) {
	tests := []struct {
		status        string
		paymentMethod string
		want          bool
	}{
		{"PENDING_INVENTORY", "COD", true},
		{"PENDING_INVENTORY", "RAIFFEISEN", true},
		{"PENDING_FRAUD_REVIEW", "RAIFFEISEN", true},
		{"PENDING_PAYMENT", "COD", true},
		{"PENDING_PAYMENT", "RAIFFEISEN", false},
		{"PENDING_FINANCE_APPROVAL", "INSTALLMENT_NLB", true},
		{"PAID", "COD", false},
		{"FAILED", "COD", false},
		{"CANCELLED", "COD", false},
		{"SHIPPED", "COD", false},
	}
	for _, test := range tests {
		if got := canCustomerCancel(test.status, test.paymentMethod); got != test.want {
			t.Errorf("canCustomerCancel(%q, %q) = %v; want %v",
				test.status, test.paymentMethod, got, test.want)
		}
	}
}

func TestNormalizedPaymentMethod(t *testing.T) {
	tests := map[string]string{
		"":                "COD",
		"cod":             "COD",
		"Raiffeisen":      "RAIFFEISEN",
		"INSTALLMENT_NLB": "INSTALLMENT_NLB",
		"bitcoin":         "",
	}
	for input, want := range tests {
		if got := normalizedPaymentMethod(input); got != want {
			t.Errorf("normalizedPaymentMethod(%q) = %q; want %q", input, got, want)
		}
	}
}

func TestReservationOrderTransition(t *testing.T) {
	tests := []struct {
		current string
		event   string
		want    string
		allowed bool
	}{
		{"PENDING_INVENTORY", "commerce.inventory.v1.ReservationMade", "PENDING_PAYMENT", true},
		{"PENDING_INVENTORY", "commerce.inventory.v1.ReservationFailed", "FAILED", true},
		{"PENDING_PAYMENT", "commerce.inventory.v1.ReservationExpired", "FAILED", true},
		{"CANCELLED", "commerce.inventory.v1.ReservationMade", "CANCELLED", true},
		{"PAID", "commerce.inventory.v1.ReservationExpired", "PAID", true},
		{"SHIPPED", "commerce.inventory.v1.ReservationExpired", "", false},
	}
	for _, test := range tests {
		got, allowed := reservationOrderTransition(test.current, test.event)
		if got != test.want || allowed != test.allowed {
			t.Errorf("%s + %s = %s, %v; want %s, %v",
				test.current, test.event, got, allowed, test.want, test.allowed)
		}
	}
}

func TestCaptureMatchesOrder(t *testing.T) {
	cases := []struct {
		amount   int64
		currency string
		want     bool
	}{
		{1000, "EUR", true}, {1000, "eur", true}, {999, "EUR", false}, {1000, "USD", false}, {0, "", true},
	}
	for _, c := range cases {
		if got := captureMatchesOrder(c.amount, c.currency, 1000, "EUR"); got != c.want {
			t.Errorf("captureMatchesOrder(%d,%q) = %v, want %v", c.amount, c.currency, got, c.want)
		}
	}
}
