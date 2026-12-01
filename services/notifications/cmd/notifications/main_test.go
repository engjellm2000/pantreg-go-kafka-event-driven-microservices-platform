package main

import (
	"strings"
	"testing"
	"time"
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
