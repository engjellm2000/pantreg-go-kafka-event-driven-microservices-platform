package main

import (
	"bytes"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

// responseCache serves repeated identical search requests from memory.
// Search responses are public (they never depend on the caller), so the key
// is the request path, query string and Cursor header.
//
// Freshness: a catalog event applied by this replica bumps the generation and
// invalidates everything at once; other replicas (which did not consume that
// event) converge within ttl. Concurrent misses for the same key wait for a
// single database query instead of stampeding.
type responseCache struct {
	ttl        time.Duration
	maxEntries int
	now        func() time.Time
	generation atomic.Uint64

	mu       sync.Mutex
	entries  map[string]cachedResponse
	inflight map[string]*inflightResponse
}

type cachedResponse struct {
	generation uint64
	expires    time.Time
	header     http.Header
	body       []byte
}

type inflightResponse struct {
	done     chan struct{}
	response *cachedResponse
}

func newResponseCache(ttl time.Duration, maxEntries int) *responseCache {
	return &responseCache{ttl: ttl, maxEntries: maxEntries, now: time.Now,
		entries: map[string]cachedResponse{}, inflight: map[string]*inflightResponse{}}
}

func searchCacheTTL() time.Duration {
	ttl, err := time.ParseDuration(os.Getenv("SEARCH_CACHE_TTL"))
	if err != nil || ttl < 0 {
		return 10 * time.Second
	}
	return ttl
}

// Invalidate drops every cached response (called after catalog changes).
func (c *responseCache) Invalidate() {
	if c != nil {
		c.generation.Add(1)
	}
}

type captureWriter struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (w *captureWriter) Header() http.Header { return w.header }
func (w *captureWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}
func (w *captureWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.body.Write(p)
}

func (c *responseCache) Wrap(next http.HandlerFunc) http.HandlerFunc {
	if c == nil || c.ttl <= 0 {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		key := r.URL.Path + "?" + r.URL.RawQuery + "\x00" + r.Header.Get("Cursor")
		generation := c.generation.Load()
		c.mu.Lock()
		if entry, ok := c.entries[key]; ok && entry.generation == generation && c.now().Before(entry.expires) {
			c.mu.Unlock()
			writeCached(w, &entry, "HIT")
			return
		}
		if flight, ok := c.inflight[key]; ok {
			c.mu.Unlock()
			select {
			case <-flight.done:
				if flight.response != nil {
					writeCached(w, flight.response, "HIT")
					return
				}
			case <-r.Context().Done():
				return
			}
			next(w, r) // the leader failed: answer this request directly
			return
		}
		flight := &inflightResponse{done: make(chan struct{})}
		c.inflight[key] = flight
		c.mu.Unlock()

		capture := &captureWriter{header: http.Header{}}
		func() {
			defer func() {
				c.mu.Lock()
				delete(c.inflight, key)
				if flight.response != nil {
					if len(c.entries) >= c.maxEntries {
						c.entries = map[string]cachedResponse{}
					}
					c.entries[key] = *flight.response
				}
				c.mu.Unlock()
				close(flight.done)
			}()
			next(capture, r)
			if capture.status == http.StatusOK {
				flight.response = &cachedResponse{generation: generation, expires: c.now().Add(c.ttl),
					header: capture.header.Clone(), body: capture.body.Bytes()}
			}
		}()
		for name, values := range capture.header {
			w.Header()[name] = values
		}
		w.Header().Set("X-Cache", "MISS")
		if capture.status == 0 {
			capture.status = http.StatusOK
		}
		w.WriteHeader(capture.status)
		_, _ = w.Write(capture.body.Bytes())
	}
}

func writeCached(w http.ResponseWriter, response *cachedResponse, state string) {
	for name, values := range response.header {
		w.Header()[name] = values
	}
	w.Header().Set("X-Cache", state)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(response.body)
}
