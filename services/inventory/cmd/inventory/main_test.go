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

func TestStockAlertEmailNamesAndLinksTheProduct(t *testing.T) {
	subject, body := stockAlertEmail("tv 55", "Televizor 55", "https://pantreg.example/")
	if subject != "Televizor 55 është sërish në stok | Pantreg" ||
		!strings.Contains(body, "https://pantreg.example/products/tv%2055") {
		t.Fatalf("email = %q / %q", subject, body)
	}
	if subject, _ := stockAlertEmail("tv", "", "https://pantreg.example"); !strings.Contains(subject, "Produkti yt") {
		t.Fatalf("without a name the subject should stay general, got %q", subject)
	}
	if got := cleanProductName("  Kufje\n\tpa  tela  " + strings.Repeat("x", 300)); strings.ContainsAny(got, "\n\t") || len([]rune(got)) != 200 {
		t.Fatalf("cleanProductName kept line breaks or length: %q", got)
	}
}
