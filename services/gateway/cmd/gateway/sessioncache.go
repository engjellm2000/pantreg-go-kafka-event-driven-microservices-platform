package main

import (
	"crypto/sha256"
	"net/http"
	"sync"
	"time"
)

const sessionCookieName = "shopclass_session"

// principalCache remembers successful session introspections for a short
// TTL so a page that fans out into several API calls costs one identity
// round trip instead of one per call.
//
// Staleness bound: a session revoked elsewhere (logout on another device,
// password change, admin suspension) stays usable on this gateway replica for
// at most ttl. Auth mutations made through this gateway evict the session
// immediately. Only positive results are cached; failures always re-ask.
type principalCache struct {
	ttl        time.Duration
	maxEntries int
	now        func() time.Time

	mu      sync.Mutex
	entries map[[32]byte]cachedPrincipal
}

type cachedPrincipal struct {
	principal introspectedPrincipal
	expires   time.Time
}

func newPrincipalCache(ttl time.Duration, maxEntries int) *principalCache {
	return &principalCache{ttl: ttl, maxEntries: maxEntries, now: time.Now, entries: map[[32]byte]cachedPrincipal{}}
}

// sessionKey hashes the session cookie value so raw tokens never sit in the
// cache. ok is false when the request carries no session cookie.
func sessionKey(r *http.Request) (key [32]byte, ok bool) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || cookie.Value == "" {
		return key, false
	}
	return sha256.Sum256([]byte(cookie.Value)), true
}

func (c *principalCache) get(key [32]byte) (introspectedPrincipal, bool) {
	if c == nil || c.ttl <= 0 {
		return introspectedPrincipal{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		return introspectedPrincipal{}, false
	}
	if !c.now().Before(entry.expires) {
		delete(c.entries, key)
		return introspectedPrincipal{}, false
	}
	return entry.principal, true
}

func (c *principalCache) put(key [32]byte, value introspectedPrincipal) {
	if c == nil || c.ttl <= 0 || value.CustomerID == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if len(c.entries) >= c.maxEntries {
		for k, entry := range c.entries { // drop expired first
			if !now.Before(entry.expires) {
				delete(c.entries, k)
			}
		}
		if len(c.entries) >= c.maxEntries {
			c.entries = map[[32]byte]cachedPrincipal{} // bounded memory beats hit rate
		}
	}
	c.entries[key] = cachedPrincipal{principal: value, expires: now.Add(c.ttl)}
}

func (c *principalCache) evict(key [32]byte) {
	if c == nil {
		return
	}
	c.mu.Lock()
	delete(c.entries, key)
	c.mu.Unlock()
}

// evictsSession reports whether a request may change what the session
// resolves to (logout, password/MFA/account changes, role changes).
func evictsSession(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return false
	}
	return r.URL.Path == "/v1/auth" || len(r.URL.Path) > len("/v1/auth/") && r.URL.Path[:len("/v1/auth/")] == "/v1/auth/"
}
