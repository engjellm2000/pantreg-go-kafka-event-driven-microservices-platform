package principal

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testPair(t *testing.T) (*Signer, *Verifier) {
	t.Helper()
	signer, err := NewSigner(base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef")))
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := NewVerifier(signer.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	return signer, verifier
}

func TestDevelopmentSeedDecodesToSeed(t *testing.T) {
	if _, err := NewSigner(DevelopmentSeed); err != nil {
		t.Fatalf("development seed must be valid: %v", err)
	}
}

func TestSignVerifyRoundTrip(t *testing.T) {
	signer, verifier := testPair(t)
	now := time.Unix(1_800_000_000, 0)
	token, err := signer.Sign(Claims{Subject: "user-1", Role: "ADMIN", Email: "a@example.test"}, now)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := verifier.Verify(token, now.Add(10*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if claims.Subject != "user-1" || claims.Role != "ADMIN" || claims.Email != "a@example.test" {
		t.Fatalf("unexpected claims %+v", claims)
	}
}

func TestVerifyRejectsExpiredTamperedAndForeignTokens(t *testing.T) {
	signer, verifier := testPair(t)
	now := time.Unix(1_800_000_000, 0)
	token, _ := signer.Sign(Claims{Subject: "user-1", Role: "CUSTOMER"}, now)
	if _, err := verifier.Verify(token, now.Add(TokenLifetime+clockSkew+time.Second)); err == nil {
		t.Fatal("expired token accepted")
	}
	payload, signature, _ := strings.Cut(token, ".")
	forged := base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"user-1","role":"ADMIN","iat":1800000000,"exp":1800000060}`))
	if _, err := verifier.Verify(forged+"."+signature, now); err == nil {
		t.Fatal("tampered claims accepted")
	}
	if _, err := verifier.Verify(payload, now); err == nil {
		t.Fatal("unsigned token accepted")
	}
	other, _ := NewSigner(base64.StdEncoding.EncodeToString([]byte("ffffffffffffffffffffffffffffffff")))
	foreign, _ := other.Sign(Claims{Subject: "user-1", Role: "ADMIN"}, now)
	if _, err := verifier.Verify(foreign, now); err == nil {
		t.Fatal("token from a different key accepted")
	}
}

func TestMiddlewareDropsForgedHeaders(t *testing.T) {
	signer, verifier := testPair(t)
	var seen http.Header
	handler := Middleware(verifier, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Clone()
	}))

	forged := httptest.NewRequest(http.MethodGet, "/", nil)
	forged.Header.Set(CustomerIDHeader, "victim")
	forged.Header.Set(RoleHeader, "SUPER_ADMIN")
	forged.Header.Set(EmailHeader, "victim@example.test")
	handler.ServeHTTP(httptest.NewRecorder(), forged)
	if seen.Get(CustomerIDHeader) != "" || seen.Get(RoleHeader) != "" || seen.Get(EmailHeader) != "" {
		t.Fatalf("forged identity headers reached the handler: %v", seen)
	}

	token, _ := signer.Sign(Claims{Subject: "user-2", Role: "CUSTOMER"}, time.Now())
	valid := httptest.NewRequest(http.MethodGet, "/", nil)
	valid.Header.Set(Header, token)
	valid.Header.Set(RoleHeader, "ADMIN")
	handler.ServeHTTP(httptest.NewRecorder(), valid)
	if seen.Get(CustomerIDHeader) != "user-2" || seen.Get(RoleHeader) != "CUSTOMER" {
		t.Fatalf("verified identity not applied: %v", seen)
	}

	bad := httptest.NewRequest(http.MethodGet, "/", nil)
	bad.Header.Set(Header, "garbage.token")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, bad)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("invalid token status = %d, want 401", recorder.Code)
	}
}

func TestSignerFromEnvRejectsDevelopmentKeyWhenRequired(t *testing.T) {
	t.Setenv("PRINCIPAL_SIGNING_KEY", DevelopmentSeed)
	if _, err := SignerFromEnv(true); err == nil {
		t.Fatal("development key accepted in production mode")
	}
	if _, err := SignerFromEnv(false); err != nil {
		t.Fatalf("development key rejected in development mode: %v", err)
	}
}
