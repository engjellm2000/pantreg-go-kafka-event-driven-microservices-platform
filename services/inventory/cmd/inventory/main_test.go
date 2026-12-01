package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestReservationExpiryContextIsBounded(t *testing.T) {
	ctx, cancel := reservationExpiryContext(context.Background())
	defer cancel()
	deadline, ok := ctx.Deadline()
	remaining := time.Until(deadline)
	if !ok || remaining <= 0 || remaining > reservationExpiryTimeout {
		t.Fatalf("reservation expiry deadline remaining = %s, has deadline = %v", remaining, ok)
	}
}

func TestValidStockAlertRequest(t *testing.T) {
	tests := []struct {
		name string
		req  stockAlertRequest
		want bool
	}{
		{name: "valid", req: stockAlertRequest{ProductID: "product-1"}, want: true},
		{name: "trims whitespace", req: stockAlertRequest{ProductID: " product-1 "}, want: true},
		{name: "empty", req: stockAlertRequest{ProductID: "  "}},
		{name: "too long", req: stockAlertRequest{ProductID: strings.Repeat("x", 161)}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := validStockAlertRequest(test.req); got != test.want {
				t.Fatalf("validStockAlertRequest() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestValidStockAlertRecipient(t *testing.T) {
	tests := []struct {
		recipient string
		want      bool
	}{
		{recipient: "customer@example.com", want: true},
		{recipient: "Customer Name <customer@example.com>"},
		{recipient: "not-an-email"},
		{recipient: "attacker@example.com\nBcc: other@example.com"},
		{recipient: ""},
	}
	for _, test := range tests {
		if got := validStockAlertRecipient(test.recipient); got != test.want {
			t.Errorf("validStockAlertRecipient(%q) = %v, want %v", test.recipient, got, test.want)
		}
	}
}
