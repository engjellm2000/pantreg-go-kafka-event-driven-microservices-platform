package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

func TestSafeOAuthReturnPath(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{input: "/account/orders?status=paid", want: "/account/orders?status=paid"},
		{input: "", want: "/account"},
		{input: "//evil.example", want: "/account"},
		{input: "https://evil.example", want: "/account"},
		{input: "/\\evil.example", want: "/account"},
		{input: "/account\r\nLocation: https://evil.example", want: "/account"},
	}
	for _, test := range tests {
		if got := safeOAuthReturnPath(test.input); got != test.want {
			t.Errorf("safeOAuthReturnPath(%q) = %q, want %q", test.input, got, test.want)
		}
	}
}

func TestVerifiedClaim(t *testing.T) {
	for _, test := range []struct {
		raw  string
		want bool
	}{
		{raw: "true", want: true},
		{raw: `"true"`, want: true},
		{raw: "false", want: false},
		{raw: `"false"`, want: false},
		{raw: "null", want: false},
	} {
		if got := verifiedClaim(json.RawMessage(test.raw)); got != test.want {
			t.Errorf("verifiedClaim(%s) = %v, want %v", test.raw, got, test.want)
		}
	}
}

func TestOAuthCredentialsRequireCompleteProviderConfig(t *testing.T) {
	t.Setenv("TEST_OAUTH_ID", "")
	t.Setenv("TEST_OAUTH_SECRET", "")
	if _, enabled, err := oauthCredentials("Test", "TEST_OAUTH_ID", "TEST_OAUTH_SECRET"); err != nil || enabled {
		t.Fatalf("empty configuration returned enabled=%v, err=%v", enabled, err)
	}
	t.Setenv("TEST_OAUTH_ID", "client-id")
	if _, _, err := oauthCredentials("Test", "TEST_OAUTH_ID", "TEST_OAUTH_SECRET"); err == nil {
		t.Fatal("partial provider configuration was accepted")
	}
	t.Setenv("TEST_OAUTH_SECRET", "client-secret")
	if credentials, enabled, err := oauthCredentials("Test", "TEST_OAUTH_ID", "TEST_OAUTH_SECRET"); err != nil || !enabled || credentials[0] != "client-id" {
		t.Fatalf("complete configuration returned %v, enabled=%v, err=%v", credentials, enabled, err)
	}
}

func TestOAuthProvidersUsePublicBFFCallbackURLs(t *testing.T) {
	for _, key := range []string{
		"GOOGLE_OAUTH_CLIENT_ID", "GOOGLE_OAUTH_CLIENT_SECRET",
		"APPLE_SERVICE_ID", "APPLE_TEAM_ID", "APPLE_KEY_ID", "APPLE_PRIVATE_KEY_BASE64",
		"FACEBOOK_APP_ID", "FACEBOOK_APP_SECRET",
	} {
		t.Setenv(key, "")
	}
	t.Setenv("GOOGLE_OAUTH_CLIENT_ID", "client-id")
	t.Setenv("GOOGLE_OAUTH_CLIENT_SECRET", "client-secret")
	providers, err := loadOAuthProviders(context.Background(), "https://shopclass.example")
	if err != nil {
		t.Fatal(err)
	}
	google, ok := providers["google"]
	if !ok || google.oauth.RedirectURL != "https://shopclass.example/api/auth/oauth/google/callback" {
		t.Fatalf("Google provider callback was not built from the public origin: %+v", google.oauth)
	}
	if _, ok := providers["apple"]; ok {
		t.Fatal("unconfigured Apple sign-in was enabled")
	}
}

func TestAppleClientSecretUsesES256AndExpectedClaims(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	config := oauthProviderConfig{
		oauth:       oauth2.Config{ClientID: "com.shopclass.web"},
		appleTeamID: "TEAM123", appleKeyID: "KEY123", applePrivateKey: key,
	}
	secret, err := appleClientSecret(config, now)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(secret, ".")
	if len(parts) != 3 {
		t.Fatalf("client secret has %d JWT parts", len(parts))
	}
	headerJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		t.Fatal(err)
	}
	var header map[string]string
	if err := json.Unmarshal(headerJSON, &header); err != nil || header["alg"] != "ES256" || header["kid"] != "KEY123" {
		t.Fatalf("unexpected JWT header: %s (%v)", headerJSON, err)
	}
	claimsJSON, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims struct {
		Issuer   string `json:"iss"`
		Subject  string `json:"sub"`
		Audience string `json:"aud"`
		IssuedAt int64  `json:"iat"`
		Expires  int64  `json:"exp"`
	}
	if err := json.Unmarshal(claimsJSON, &claims); err != nil {
		t.Fatal(err)
	}
	if claims.Issuer != "TEAM123" || claims.Subject != "com.shopclass.web" || claims.Audience != "https://appleid.apple.com" ||
		claims.IssuedAt != now.Unix() || claims.Expires <= claims.IssuedAt || claims.Expires-claims.IssuedAt > int64(5*time.Minute/time.Second) {
		t.Fatalf("unexpected JWT claims: %+v", claims)
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(signature) != 64 {
		t.Fatalf("invalid ES256 signature length: %d (%v)", len(signature), err)
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	r := new(big.Int).SetBytes(signature[:32])
	s := new(big.Int).SetBytes(signature[32:])
	if !ecdsa.Verify(&key.PublicKey, digest[:], r, s) {
		t.Fatal("Apple client secret signature could not be verified")
	}
}

func TestParseApplePrivateKey(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encodedKey, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	pemKey := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encodedKey})
	parsed, err := parseApplePrivateKey(base64.StdEncoding.EncodeToString(pemKey))
	if err != nil || parsed.Curve != elliptic.P256() {
		t.Fatalf("parseApplePrivateKey() error = %v", err)
	}
}

func TestOAuthProvidersListDoesNotExposeCredentials(t *testing.T) {
	handler := (&app{oauthProviders: map[string]oauthProviderConfig{
		"google": {oauth: oauth2.Config{ClientID: "public-client-id", ClientSecret: "private-secret"}},
	}}).oauthProvidersList
	recorder := httptest.NewRecorder()
	handler(recorder, httptest.NewRequest("GET", "/v1/auth/oauth/providers", nil))
	if recorder.Code != 200 || strings.Contains(recorder.Body.String(), "private-secret") {
		t.Fatalf("provider list response status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"google":true`) || !strings.Contains(recorder.Body.String(), `"apple":false`) {
		t.Fatalf("provider list response has unexpected shape: %s", recorder.Body.String())
	}
}
