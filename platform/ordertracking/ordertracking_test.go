package ordertracking

import (
	"strings"
	"testing"
	"time"
)

const secret = "0123456789abcdef0123456789abcdef-test"

func TestSignAndVerify(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	token := Sign(secret, "order-1", now.Add(Lifetime))
	orderID, ok := Verify(secret, token, now)
	if !ok || orderID != "order-1" {
		t.Fatalf("Verify = %q %v, want order-1 true", orderID, ok)
	}
	if _, ok := Verify(secret, token, now.Add(Lifetime)); ok {
		t.Fatal("token accepted at its expiry")
	}
}

func TestVerifyRejectsTampering(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	token := Sign(secret, "order-1", now.Add(time.Hour))
	payload, sig, _ := strings.Cut(token, ".")
	other := Sign(secret, "order-2", now.Add(time.Hour))
	otherPayload, _, _ := strings.Cut(other, ".")

	for name, candidate := range map[string]string{
		"other order's payload with this signature": otherPayload + "." + sig,
		"signed with another secret":                Sign(secret+"x", "order-1", now.Add(time.Hour)),
		"signature cut short":                       payload + "." + sig[:10],
		"no signature":                              payload,
		"empty":                                     "",
		"not base64":                                "!!!.???",
		"oversized":                                 strings.Repeat("a", 600),
	} {
		if id, ok := Verify(secret, candidate, now); ok {
			t.Errorf("%s: accepted as %q", name, id)
		}
	}
	// A short secret disables verification entirely.
	if _, ok := Verify("short", Sign("short", "order-1", now.Add(time.Hour)), now); ok {
		t.Error("token accepted with a too-short secret")
	}
}

func TestSecretRequiresMinimumLength(t *testing.T) {
	t.Setenv("ORDER_TRACKING_SECRET", "too-short")
	if Secret() != "" {
		t.Fatal("short secret accepted")
	}
	t.Setenv("ORDER_TRACKING_SECRET", secret)
	if Secret() != secret {
		t.Fatal("valid secret rejected")
	}
}
