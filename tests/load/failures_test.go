package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestFailureReason(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"error message": {&httpError{"POST", "/v1/checkouts", 503, `{"error":"database unavailable","id":"x1"}`}, "HTTP 503: database unavailable"},
		"no message":    {&httpError{"GET", "/v1/products", 502, "<html>Bad gateway</html>"}, "HTTP 502"},
		"long message": {&httpError{"GET", "/v1/search", 400, `{"error":"` + strings.Repeat("x", 100) + `"}`},
			"HTTP 400: " + strings.Repeat("x", 77) + "..."},
		"deadline": {fmt.Errorf("Get: %w", context.DeadlineExceeded), "timeout"},
		"refused":  {fmt.Errorf("dial: %w", syscall.ECONNREFUSED), "connection refused"},
		"reset":    {fmt.Errorf("read: %w", syscall.ECONNRESET), "connection reset"},
		"eof":      {fmt.Errorf("read: %w", io.ErrUnexpectedEOF), "connection closed (EOF)"},
		"other":    {errors.New("tls: handshake failure"), "tls: handshake failure"},
	} {
		if got := failureReason(tc.err); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

// Requests through the real client: an HTTP failure keeps the service's
// message, and a client timeout reads "timeout".
func TestClientFailuresAreGrouped(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			time.Sleep(200 * time.Millisecond)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":"quote already consumed"}`))
	}))
	defer server.Close()
	gateway = server.URL
	c := newClient()

	s := newStats()
	_, err := c.do("POST", "/v1/checkouts", map[string]string{}, nil, nil)
	s.record("POST /v1/checkouts", time.Millisecond, err)
	c.http.Timeout = 50 * time.Millisecond
	_, err = c.do("GET", "/slow", nil, nil, nil)
	s.record("GET /slow", time.Millisecond, err)
	s.record("GET /ok", time.Millisecond, nil)
	s.fail("saga checkout->CONFIRMED", "ended FAILED")

	var out strings.Builder
	s.report(&out, time.Second)
	for _, want := range []string{
		"failures by reason:",
		"  POST /v1/checkouts (1)\n          1  HTTP 409: quote already consumed\n",
		"  GET /slow (1)\n          1  timeout\n",
		"  saga checkout->CONFIRMED (1)\n          1  ended FAILED\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("report lacks %q:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "GET /ok (") {
		t.Fatalf("an endpoint without failures is listed:\n%s", out.String())
	}
}

func TestFailureSummaryKeepsTopReasons(t *testing.T) {
	failures := map[string]map[string]int{"GET /v1/search": {}}
	for i := 1; i <= 7; i++ {
		failures["GET /v1/search"][fmt.Sprintf("HTTP 5%02d", i)] = i
	}
	var out strings.Builder
	writeFailures(&out, failures)
	text := out.String()
	if !strings.Contains(text, "GET /v1/search (28)") || !strings.Contains(text, "      7  HTTP 507\n") ||
		!strings.Contains(text, "      3  other reasons\n") || strings.Contains(text, "HTTP 502") {
		t.Fatalf("summary:\n%s", text)
	}
	if strings.Index(text, "HTTP 507") > strings.Index(text, "HTTP 506") {
		t.Fatalf("not most frequent first:\n%s", text)
	}
	out.Reset()
	writeFailures(&out, map[string]map[string]int{})
	if out.Len() != 0 {
		t.Fatalf("summary without failures: %q", out.String())
	}
}
