package httpx

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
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
// client span per call. The span's url.full keeps query parameter names but
// not their values: queries carry signed order links (?t=), OAuth codes and
// search terms, and traces are kept far longer and read far more widely
// than the requests themselves.
func TracingTransport(base http.RoundTripper) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	return otelhttp.NewTransport(redactQueryTransport{base},
		otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string { return "call " + spanName(r) }),
	)
}

// redactQueryTransport runs inside otelhttp's transport, where the request
// context holds the client span, and overwrites the url.full it recorded.
type redactQueryTransport struct{ base http.RoundTripper }

func (t redactQueryTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL != nil && r.URL.RawQuery != "" {
		trace.SpanFromContext(r.Context()).SetAttributes(attribute.String("url.full", redactedURL(r.URL)))
	}
	return t.base.RoundTrip(r)
}

// redactedURL is u without credentials and with every query value replaced.
func redactedURL(u *url.URL) string {
	redacted := *u
	redacted.User = nil
	query := u.Query()
	for key, values := range query {
		for i := range values {
			values[i] = "REDACTED"
		}
		query[key] = values
	}
	redacted.RawQuery = query.Encode()
	return redacted.String()
}

// spanTraceparent renders the active span as a W3C traceparent header.
func spanTraceparent(span trace.SpanContext) string {
	flags := "00"
	if span.IsSampled() {
		flags = "01"
	}
	return "00-" + span.TraceID().String() + "-" + span.SpanID().String() + "-" + flags
}
