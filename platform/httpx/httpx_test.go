package httpx

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIsPlatformAdminAcceptsOnlyElevatedRoles(t *testing.T) {
	for _, role := range []string{"", "CUSTOMER", "SELLER", "FULFILMENT", "MANAGER"} {
		if IsPlatformAdmin(role) {
			t.Fatalf("role %q unexpectedly treated as a platform administrator", role)
		}
	}
	for _, role := range []string{"ADMIN", "SUPER_ADMIN"} {
		if !IsPlatformAdmin(role) {
			t.Fatalf("role %q was not treated as a platform administrator", role)
		}
	}
}

func TestLivenessDoesNotDependOnRequestContext(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/livez", nil)
	ctx, cancel := context.WithCancel(request.Context())
	cancel()
	request = request.WithContext(ctx)
	response := httptest.NewRecorder()

	Liveness(response, request)

	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"status":"ok"`) {
		t.Fatalf("liveness response = %d %q, want 200 ok", response.Code, response.Body.String())
	}
}

func TestCorrelationMiddlewarePropagatesInboundID(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Correlation-ID", "corr-1")
	var got string
	h := Correlation(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = CorrelationID(r)
	}))
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if got != "corr-1" || res.Header().Get("X-Correlation-ID") != "corr-1" {
		t.Fatalf("correlation id not propagated: handler=%q response=%q", got, res.Header().Get("X-Correlation-ID"))
	}
	if req.Header.Get("X-Correlation-ID") != "corr-1" {
		t.Fatalf("correlation id not written back to request: header=%q", req.Header.Get("X-Correlation-ID"))
	}
}

func TestCorrelationMiddlewareGeneratesID(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	var got string
	h := Correlation(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = CorrelationID(r)
	}))
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if got == "" || res.Header().Get("X-Correlation-ID") != got {
		t.Fatalf("generated correlation id not propagated: handler=%q response=%q", got, res.Header().Get("X-Correlation-ID"))
	}
}

func TestCorrelationMiddlewareRejectsOversizedID(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	original := strings.Repeat("x", maxCorrelationIDLength+1)
	req.Header.Set("X-Correlation-ID", original)
	var got string
	h := Correlation(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = CorrelationID(r)
	}))
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if got == "" || got == original || len(got) > maxCorrelationIDLength {
		t.Fatalf("oversized correlation id was not replaced: handler=%q", got)
	}
	if res.Header().Get("X-Correlation-ID") != got {
		t.Fatalf("replacement correlation id not propagated: handler=%q response=%q", got, res.Header().Get("X-Correlation-ID"))
	}
}

func TestCorrelationMiddlewareRejectsInvalidCharacters(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	original := "corr id\nwith spaces"
	req.Header.Set("X-Correlation-ID", original)
	var got string
	h := Correlation(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = CorrelationID(r)
	}))
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if got == "" || got == original {
		t.Fatalf("invalid correlation id was not replaced: handler=%q", got)
	}
}

func TestCorrelationMiddlewarePropagatesW3CTraceparent(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	var got string
	h := Correlation(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = Traceparent(r)
	}))
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if !strings.HasPrefix(got, "00-4bf92f3577b34da6a3ce929d0e0e4736-") || !strings.HasSuffix(got, "-01") {
		t.Fatalf("traceparent did not preserve trace ID and flags: %q", got)
	}
	if res.Header().Get("Traceparent") != got {
		t.Fatalf("response traceparent = %q, want %q", res.Header().Get("Traceparent"), got)
	}
	if req.Header.Get("Traceparent") != got {
		t.Fatalf("request traceparent = %q, want %q", req.Header.Get("Traceparent"), got)
	}
}

func TestCorrelationMiddlewareRejectsInvalidTraceparent(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Traceparent", "garbage")
	var got string
	h := Correlation(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = Traceparent(r)
	}))
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if !validTraceparent(got) {
		t.Fatalf("invalid traceparent was not replaced: %q", got)
	}
}
