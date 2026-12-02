// Package ordertracking signs and verifies order tracking links.
//
// A guest has no account; the only key to their order lives in the browser
// they ordered from. Order emails therefore carry a link with a token that
// grants read-only access to that one order until it expires. The token is
// <payload>.<signature>, both base64url: the payload is "<orderID>|<unix
// expiry>[|documents]", the signature HMAC-SHA256 over a versioned prefix
// and the payload, with ORDER_TRACKING_SECRET shared by the services that
// sign (notifications, invoicing) and verify (orders, invoicing,
// fulfilment).
//
// A plain token shows the order's status and items. A documents token, sent
// once the order is delivered or invoiced (delivered, invoice, credit note
// and refund emails), also downloads the order's issued documents, which
// carry the buyer's name and address, and requests a return. A plain token
// forwarded to someone else can do neither.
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

const documentsScope = "documents"

// Sign returns a token that tracks orderID until expires.
func Sign(secret, orderID string, expires time.Time) string {
	return sign(secret, orderID+"|"+strconv.FormatInt(expires.Unix(), 10))
}

// SignDocuments returns a token that tracks orderID and downloads its issued
// invoices and credit notes until expires.
func SignDocuments(secret, orderID string, expires time.Time) string {
	return sign(secret, orderID+"|"+strconv.FormatInt(expires.Unix(), 10)+"|"+documentsScope)
}

// Verify returns the order ID a token (plain or documents) tracks, if the
// token was signed with secret and has not expired at now.
func Verify(secret, token string, now time.Time) (string, bool) {
	orderID, _, ok := verify(secret, token, now)
	return orderID, ok
}

// VerifyDocuments is Verify for documents tokens only.
func VerifyDocuments(secret, token string, now time.Time) (string, bool) {
	orderID, documents, ok := verify(secret, token, now)
	if !ok || !documents {
		return "", false
	}
	return orderID, true
}

func sign(secret, payload string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." +
		base64.RawURLEncoding.EncodeToString(signature(secret, payload))
}

func verify(secret, token string, now time.Time) (orderID string, documents, ok bool) {
	if len(secret) < minSecretLength || len(token) > 512 {
		return "", false, false
	}
	encodedPayload, encodedSignature, found := strings.Cut(token, ".")
	if !found {
		return "", false, false
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(encodedPayload)
	if err != nil {
		return "", false, false
	}
	given, err := base64.RawURLEncoding.DecodeString(encodedSignature)
	if err != nil || !hmac.Equal(given, signature(secret, string(payloadBytes))) {
		return "", false, false
	}
	fields := strings.Split(string(payloadBytes), "|")
	if len(fields) < 2 || len(fields) > 3 || fields[0] == "" || len(fields[0]) > 128 {
		return "", false, false
	}
	if len(fields) == 3 && fields[2] != documentsScope {
		return "", false, false
	}
	unix, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil || !now.Before(time.Unix(unix, 0)) {
		return "", false, false
	}
	return fields[0], len(fields) == 3, true
}

func signature(secret, payload string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(domain + payload))
	return mac.Sum(nil)
}
