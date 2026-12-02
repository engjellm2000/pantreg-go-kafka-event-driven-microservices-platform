package ordertracking

import (
	"encoding/base64"
	"strconv"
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

// A documents token also tracks the order; a plain token never downloads
// documents, and the scope cannot be added without the secret.
func TestDocumentsScope(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	documents := SignDocuments(secret, "order-1", now.Add(time.Hour))
	if id, ok := VerifyDocuments(secret, documents, now); !ok || id != "order-1" {
		t.Fatalf("VerifyDocuments = %q %v", id, ok)
	}
	if id, ok := Verify(secret, documents, now); !ok || id != "order-1" {
		t.Fatalf("documents token does not track: %q %v", id, ok)
	}
	plain := Sign(secret, "order-1", now.Add(time.Hour))
	if _, ok := VerifyDocuments(secret, plain, now); ok {
		t.Fatal("plain token downloads documents")
	}
	_, plainSignature, _ := strings.Cut(plain, ".")
	widened := base64.RawURLEncoding.EncodeToString([]byte("order-1|"+strconv.FormatInt(now.Add(time.Hour).Unix(), 10)+"|documents")) + "." + plainSignature
	if _, ok := VerifyDocuments(secret, widened, now); ok {
		t.Fatal("scope added to a plain token was accepted")
	}
	if _, ok := VerifyDocuments(secret, SignDocuments(secret, "order-1", now.Add(-time.Second)), now); ok {
		t.Fatal("expired documents token accepted")
	}
	if _, ok := Verify(secret, sign(secret, "order-1|"+strconv.FormatInt(now.Add(time.Hour).Unix(), 10)+"|admin"), now); ok {
		t.Fatal("unknown scope accepted")
	}
}
