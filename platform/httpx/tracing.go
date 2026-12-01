package httpx

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/trace"

	"github.com/shopclass/commerce/platform/tracing"
)

// ServiceName is the name used in logs and traces (SHOPCLASS_SERVICE, else
// the binary name).
func ServiceName() string {
	if service := strings.TrimSpace(os.Getenv("SHOPCLASS_SERVICE")); service != "" {
		return service
	}
	return strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
}

func untracedPath(path string) bool {
	switch path {
	case "/healthz", "/livez", "/readyz", "/metrics":
		return true
	}
	return false
}

// spanName keeps span names low-cardinality: method plus the first two path
// segments ("GET /v1/orders" for /v1/orders/abc/cancel).
func spanName(r *http.Request) string {
	parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/"), "/", 3)
	if len(parts) > 2 {
		parts = parts[:2]
	}
	return r.Method + " /" + strings.Join(parts, "/")
}

// withTracing starts a server span per request. A request that carries a
// 32-hex correlation ID but no traceparent (an API client, a webhook) is
// traced under that ID, like the Kafka steps of the flow it starts.
func withTracing(next http.Handler, service string) http.Handler {
	traced := otelhttp.NewHandler(next, service,
		otelhttp.WithFilter(func(r *http.Request) bool { return !untracedPath(r.URL.Path) }),
		otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string { return spanName(r) }),
	)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Traceparent") == "" {
			r = r.WithContext(tracing.ContextForCorrelation(r.Context(), r.Header.Get("X-Correlation-ID")))
		}
		traced.ServeHTTP(w, r)
	})
}

// TracingTransport propagates the trace to upstream services and records a
// client span per call.
func TracingTransport(base http.RoundTripper) http.RoundTripper {
	return otelhttp.NewTransport(base,
		otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string { return "call " + spanName(r) }),
	)
}

// spanTraceparent renders the active span as a W3C traceparent header.
func spanTraceparent(span trace.SpanContext) string {
	flags := "00"
	if span.IsSampled() {
		flags = "01"
	}
	return "00-" + span.TraceID().String() + "-" + span.SpanID().String() + "-" + flags
}
