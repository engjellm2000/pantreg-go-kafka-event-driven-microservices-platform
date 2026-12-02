package httpx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// Client spans must not keep query values: a signed order link (?t=) in a
// trace would open that order for anyone who can read traces.
func TestTracingTransportRedactsQueryValues(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(provider)
	defer otel.SetTracerProvider(previous)

	var received string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received = r.URL.RawQuery
	}))
	defer server.Close()
	client := &http.Client{Transport: TracingTransport(nil)}

	const token = "b3JkZXItMXwxODA0MDAwMDAw.c2lnbmF0dXJl"
	response, err := client.Get(server.URL + "/v1/order-tracking?t=" + token + "&limit=5")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if received != "t="+token+"&limit=5" {
		t.Fatalf("upstream received %q; the query must reach the service unchanged", received)
	}
	response, err = client.Get(server.URL + "/v1/products")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()

	spans := recorder.Ended()
	if len(spans) != 2 {
		t.Fatalf("spans = %d, want 2", len(spans))
	}
	full := map[string]string{}
	for _, span := range spans {
		for _, attribute := range span.Attributes() {
			if attribute.Key == "url.full" {
				full[span.Name()] = attribute.Value.AsString()
			}
		}
	}
	tracked := full["call GET /v1/order-tracking"]
	if strings.Contains(tracked, token) || !strings.HasSuffix(tracked, "/v1/order-tracking?limit=REDACTED&t=REDACTED") {
		t.Fatalf("url.full = %q", tracked)
	}
	if plain := full["call GET /v1/products"]; !strings.HasSuffix(plain, "/v1/products") {
		t.Fatalf("url.full without a query = %q", plain)
	}
}
