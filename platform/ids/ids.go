package ids

import (
	"crypto/rand"
	"encoding/hex"
)

// New creates an opaque, URL-safe identifier suitable for aggregate and event IDs.
func New() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic("secure random source unavailable")
	}
	return hex.EncodeToString(b)
}
