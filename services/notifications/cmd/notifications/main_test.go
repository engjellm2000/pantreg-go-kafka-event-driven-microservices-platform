package main

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/shopclass/commerce/platform/ordertracking"
)

func TestValidAddress(t *testing.T) {
	if !validAddress("customer@example.test") {
		t.Fatal("valid address rejected")
	}
	for _, value := range []string{"", "not-an-address", "customer@example.test\r\nBcc: attacker@example.test"} {
		if validAddress(value) {
			t.Fatalf("invalid address accepted: %q", value)
		}
	}
}

func TestValidHeader(t *testing.T) {
	if !validHeader("Verify your ShopClass email") {
		t.Fatal("valid subject rejected")
	}
	for _, value := range []string{"", "Subject\r\nBcc: attacker@example.test"} {
		if validHeader(value) {
			t.Fatalf("unsafe header accepted: %q", value)
		}
	}
}

func TestBuildMessageEncodesAlbanianText(t *testing.T) {
	message := string(buildMessage("noreply@shop.example", "a@example.test", "Porosia u nis | ShopClass – çështje ë",
		"Përshëndetje,\nPorosia u nis.", "order-placed:abc", time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)))
	if !strings.Contains(message, "Subject: =?utf-8?q?") {
		t.Fatalf("subject is not RFC 2047 encoded: %q", message)
	}
	if !strings.Contains(message, "Content-Transfer-Encoding: quoted-printable") || strings.Contains(message, "ë") {
		t.Fatalf("body is not quoted-printable: %q", message)
	}
	if !strings.Contains(message, "Message-ID: <order-placed.abc@shop.example>") {
		t.Fatalf("message id = %q", message)
	}
}

func TestReservedDomain(t *testing.T) {
	for address, want := range map[string]bool{
		"load@example.test":           true,
		"Load@Example.TEST":           true,
		"a@shop.test":                 true,
		"a@example.com":               true,
		"a@mail.example.org":          true,
		"a@example.net.":              true,
		"a@foo.invalid":               true,
		"a@localhost":                 true,
		"a@site.example":              true,
		"buyer@gmail.com":             false,
		"buyer@notexample.com":        false,
		"buyer@example.com.al":        false,
		"buyer@testing.al":            false,
		"no-at-sign":                  false,
		"buyer@example.community.org": false,
	} {
		if got := reservedDomain(address); got != want {
			t.Errorf("reservedDomain(%q) = %v, want %v", address, got, want)
		}
	}
}

// Guests get a signed tracking link to their order; customers with an
// account, and everyone when no secret is configured, get the account page.
func TestOrderURL(t *testing.T) {
	t.Setenv("APP_PUBLIC_URL", "https://shop.example/")
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

	t.Setenv("ORDER_TRACKING_SECRET", "")
	if got := orderURL("o1", "guest-abc", now); got != "https://shop.example/account" {
		t.Fatalf("without a secret = %q, want the account page", got)
	}

	const secret = "0123456789abcdef0123456789abcdef-test"
	t.Setenv("ORDER_TRACKING_SECRET", secret)
	if got := orderURL("o1", "customer-1", now); got != "https://shop.example/account" {
		t.Fatalf("customer with an account = %q, want the account page", got)
	}
	got := orderURL("o1", "guest-abc", now)
	prefix := "https://shop.example/orders/track?t="
	if !strings.HasPrefix(got, prefix) {
		t.Fatalf("guest link = %q", got)
	}
	token, err := url.QueryUnescape(strings.TrimPrefix(got, prefix))
	if err != nil {
		t.Fatal(err)
	}
	if orderID, ok := ordertracking.Verify(secret, token, now.Add(ordertracking.Lifetime-time.Minute)); !ok || orderID != "o1" {
		t.Fatalf("guest link token = %q %v, want o1 valid until the lifetime ends", orderID, ok)
	}
	if _, ok := ordertracking.VerifyDocuments(secret, token, now); ok {
		t.Fatal("order email link downloads documents")
	}
	documents, err := url.QueryUnescape(strings.TrimPrefix(orderDocumentsURL("o1", "guest-abc", now), prefix))
	if err != nil {
		t.Fatal(err)
	}
	if orderID, ok := ordertracking.VerifyDocuments(secret, documents, now); !ok || orderID != "o1" {
		t.Fatalf("refund email link = %q %v, want a documents link for o1", orderID, ok)
	}
	if got := orderDocumentsURL("o1", "customer-1", now); got != "https://shop.example/account" {
		t.Fatalf("documents link for an account customer = %q", got)
	}
}
