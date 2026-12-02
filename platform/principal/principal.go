// Package principal carries the caller identity from the gateway to internal
// services as a short-lived Ed25519-signed token.
//
// Only the gateway holds the private key. Every other service holds only the
// public key, so a compromised service (or any other peer on the network) can
// verify identities but cannot mint them. Services must never read the plain
// X-Customer-ID / X-Principal-Role / X-Customer-Email headers unless they were
// populated by Middleware from a verified token.
package principal

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

// Header carries the signed token between the gateway and services.
const Header = "X-Principal"

// Headers that services read after Middleware has verified the token.
const (
	CustomerIDHeader = "X-Customer-ID"
	RoleHeader       = "X-Principal-Role"
	EmailHeader      = "X-Customer-Email"
)

const (
	// TokenLifetime bounds replay of a captured token.
	TokenLifetime = 60 * time.Second
	clockSkew     = 30 * time.Second
	maxTokenBytes = 4096
)

// DevelopmentSeed is the published development signing seed from .env.example.
// Signer refuses to use it when RequireProductionKey is set.
const DevelopmentSeed = "c2hvcGNsYXNzLWRldmVsb3BtZW50LW9ubHkta2V5ISE="

// DevelopmentVerifyKey is the public half of DevelopmentSeed (.env.example).
// A service that trusts it would accept tokens anyone can sign.
const DevelopmentVerifyKey = "33g3xkGl1sAAsBtO1SmQIyaAB/J9Oe8aALpprWshxPA="

// Claims is the identity asserted by the gateway.
type Claims struct {
	Subject   string `json:"sub"`
	Role      string `json:"role,omitempty"`
	Email     string `json:"email,omitempty"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
}

// Signer mints tokens. Only the gateway constructs one.
type Signer struct{ key ed25519.PrivateKey }

// Verifier checks tokens. Every service that reads identity headers has one.
type Verifier struct{ key ed25519.PublicKey }

// NewSigner decodes a base64 32-byte Ed25519 seed.
func NewSigner(seedBase64 string) (*Signer, error) {
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(seedBase64))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("principal signing key must be a base64-encoded 32-byte Ed25519 seed")
	}
	return &Signer{key: ed25519.NewKeyFromSeed(seed)}, nil
}

// NewVerifier decodes a base64 32-byte Ed25519 public key.
func NewVerifier(publicKeyBase64 string) (*Verifier, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(publicKeyBase64))
	if err != nil || len(key) != ed25519.PublicKeySize {
		return nil, errors.New("principal verify key must be a base64-encoded 32-byte Ed25519 public key")
	}
	return &Verifier{key: ed25519.PublicKey(key)}, nil
}

// PublicKey returns the base64 public key matching the signer.
func (s *Signer) PublicKey() string {
	return base64.StdEncoding.EncodeToString(s.key.Public().(ed25519.PublicKey))
}

// Sign returns a token valid for TokenLifetime from now.
func (s *Signer) Sign(claims Claims, now time.Time) (string, error) {
	if claims.Subject == "" {
		return "", errors.New("principal subject is required")
	}
	claims.IssuedAt = now.Unix()
	claims.ExpiresAt = now.Add(TokenLifetime).Unix()
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	signature := ed25519.Sign(s.key, []byte(encoded))
	return encoded + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

// Verify checks the signature and validity window.
func (v *Verifier) Verify(token string, now time.Time) (Claims, error) {
	if token == "" || len(token) > maxTokenBytes {
		return Claims{}, errors.New("principal token is missing or too large")
	}
	encoded, signaturePart, ok := strings.Cut(token, ".")
	if !ok {
		return Claims{}, errors.New("principal token is malformed")
	}
	signature, err := base64.RawURLEncoding.DecodeString(signaturePart)
	if err != nil || !ed25519.Verify(v.key, []byte(encoded), signature) {
		return Claims{}, errors.New("principal token signature is invalid")
	}
	payload, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return Claims{}, errors.New("principal token is malformed")
	}
	var claims Claims
	if err := json.Unmarshal(payload, &claims); err != nil || claims.Subject == "" {
		return Claims{}, errors.New("principal token claims are invalid")
	}
	unix := now.Unix()
	if claims.ExpiresAt < unix-int64(clockSkew/time.Second) ||
		claims.IssuedAt > unix+int64(clockSkew/time.Second) ||
		claims.ExpiresAt-claims.IssuedAt > int64(TokenLifetime/time.Second) {
		return Claims{}, errors.New("principal token is expired or not yet valid")
	}
	return claims, nil
}

// Middleware strips every identity header from the inbound request and
// re-populates them only from a verified token. A request without a token is
// anonymous; a request with an invalid token is rejected.
func Middleware(verifier *Verifier, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := r.Header.Get(Header)
		r.Header.Del(CustomerIDHeader)
		r.Header.Del(RoleHeader)
		r.Header.Del(EmailHeader)
		if token != "" {
			claims, err := verifier.Verify(token, time.Now())
			if err != nil {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"invalid principal token"}` + "\n"))
				return
			}
			r.Header.Set(CustomerIDHeader, claims.Subject)
			if claims.Role != "" {
				r.Header.Set(RoleHeader, claims.Role)
			}
			if claims.Email != "" {
				r.Header.Set(EmailHeader, claims.Email)
			}
		}
		next.ServeHTTP(w, r)
	})
}

// Protect wraps a service handler with Middleware using PRINCIPAL_VERIFY_KEY.
// The process exits if the key is absent or invalid: failing open here would
// make every identity header forgeable.
func Protect(next http.Handler) http.Handler {
	verifier, err := NewVerifier(os.Getenv("PRINCIPAL_VERIFY_KEY"))
	if err != nil {
		log.Fatalf("PRINCIPAL_VERIFY_KEY: %v", err)
	}
	return Middleware(verifier, next)
}

// SignerFromEnv loads PRINCIPAL_SIGNING_KEY. When requireProductionKey is true
// the published development seed is rejected.
func SignerFromEnv(requireProductionKey bool) (*Signer, error) {
	raw := strings.TrimSpace(os.Getenv("PRINCIPAL_SIGNING_KEY"))
	if requireProductionKey && raw == DevelopmentSeed {
		return nil, fmt.Errorf("PRINCIPAL_SIGNING_KEY is the published development key; generate one with go run ./platform/principal/cmd/keygen")
	}
	return NewSigner(raw)
}

// Forward copies the caller's token onto an outbound service-to-service request
// so the downstream service authorises the same end user.
func Forward(from, to *http.Request) {
	if token := from.Header.Get(Header); token != "" {
		to.Header.Set(Header, token)
	}
}
