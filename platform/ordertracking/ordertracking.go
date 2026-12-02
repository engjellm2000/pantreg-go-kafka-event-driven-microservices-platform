// Package ordertracking signs and verifies order tracking links.
//
// A guest has no account; the only key to their order lives in the browser
// they ordered from. Order emails therefore carry a link with a token that
// grants read-only access to that one order until it expires. The token is
// <payload>.<signature>, both base64url: the payload is "<orderID>|<unix
// expiry>", the signature HMAC-SHA256 over a versioned prefix and the
// payload, with ORDER_TRACKING_SECRET shared by notifications (signs) and
// orders (verifies).
package ordertracking

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"os"
	"strconv"
	"strings"
	"time"
)

// Lifetime covers delivery plus the 14-day return window with room to spare.
const Lifetime = 90 * 24 * time.Hour

const domain = "shopclass:order-tracking:v1:"

// minSecretLength rejects secrets too short to sign with.
const minSecretLength = 32

// Secret returns ORDER_TRACKING_SECRET, or "" (links disabled) when it is
// unset or too short.
func Secret() string {
	secret := os.Getenv("ORDER_TRACKING_SECRET")
	if len(secret) < minSecretLength {
		return ""
	}
	return secret
}

// Sign returns a token for orderID valid until expires.
func Sign(secret, orderID string, expires time.Time) string {
	payload := orderID + "|" + strconv.FormatInt(expires.Unix(), 10)
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." +
		base64.RawURLEncoding.EncodeToString(signature(secret, payload))
}

// Verify returns the order ID a token grants access to, if the token was
// signed with secret and has not expired at now.
func Verify(secret, token string, now time.Time) (string, bool) {
	if len(secret) < minSecretLength || len(token) > 512 {
		return "", false
	}
	encodedPayload, encodedSignature, found := strings.Cut(token, ".")
	if !found {
		return "", false
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(encodedPayload)
	if err != nil {
		return "", false
	}
	given, err := base64.RawURLEncoding.DecodeString(encodedSignature)
	if err != nil || !hmac.Equal(given, signature(secret, string(payloadBytes))) {
		return "", false
	}
	orderID, expiry, found := strings.Cut(string(payloadBytes), "|")
	if !found || orderID == "" || len(orderID) > 128 {
		return "", false
	}
	unix, err := strconv.ParseInt(expiry, 10, 64)
	if err != nil || !now.Before(time.Unix(unix, 0)) {
		return "", false
	}
	return orderID, true
}

func signature(secret, payload string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(domain + payload))
	return mac.Sum(nil)
}
