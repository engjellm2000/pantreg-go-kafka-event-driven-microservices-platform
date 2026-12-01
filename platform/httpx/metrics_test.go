package httpx

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/shopclass/commerce/platform/dbx"
)

func TestWithMetricsProtectsEndpointAndUsesStableRouteLabels(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/orders/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	})
	handler := WithMetrics(mux, "metrics-secret")

	request := httptest.NewRequest(http.MethodGet, "/v1/orders/private-order-id", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("request status = %d, want %d", response.Code, http.StatusAccepted)
	}

	unauthorized := httptest.NewRecorder()
	handler.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized metrics status = %d, want %d", unauthorized.Code, http.StatusUnauthorized)
	}

	metricsRequest := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	metricsRequest.Header.Set("Authorization", "Bearer metrics-secret")
	metricsResponse := httptest.NewRecorder()
	handler.ServeHTTP(metricsResponse, metricsRequest)
	body := metricsResponse.Body.String()
	if metricsResponse.Code != http.StatusOK ||
		!strings.Contains(body, `route="GET /v1/orders/{id}"`) ||
		!strings.Contains(body, `status="202"`) ||
		!strings.Contains(body, "eventbus_dlq_messages_published_total ") ||
		strings.Contains(body, "private-order-id") {
		t.Fatalf("metrics response was not protected or used an unsafe route label: status=%d body=%s", metricsResponse.Code, body)
	}
}

func TestLogRequestIncludesSafeOperationalFields(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&output, nil))
	request := httptest.NewRequest(http.MethodGet, "/v1/orders/private-id?access_token=secret-value", nil)
	request.Header.Set("X-Correlation-ID", "corr-test")
	request.Header.Set("Traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	request = request.WithContext(context.WithValue(request.Context(), correlationKey{}, "corr-test"))
	request = request.WithContext(context.WithValue(request.Context(), traceKey{}, request.Header.Get("Traceparent")))

	logRequestWith(logger, request, http.MethodGet, "GET /v1/orders/{id}", http.StatusOK, 12*time.Millisecond, "orders")
	log := output.String()
	for _, field := range []string{
		`service=orders`,
		`method=GET`,
		`route="GET /v1/orders/{id}"`,
		`status_code=200`,
		`correlation_id=corr-test`,
		`trace_id=4bf92f3577b34da6a3ce929d0e0e4736`,
	} {
		if !strings.Contains(log, field) {
			t.Errorf("request log missing %q: %s", field, log)
		}
	}
	if strings.Contains(log, "private-id") || strings.Contains(log, "secret-value") {
		t.Errorf("request log contains private URL data: %s", log)
	}
}

func TestLogRequestSkipsHealthChecks(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&output, nil))
	logRequestWith(logger, httptest.NewRequest(http.MethodGet, "/readyz", nil), http.MethodGet, "GET /readyz", http.StatusOK, time.Millisecond, "catalog")
	if output.Len() != 0 {
		t.Fatalf("health check was logged: %s", output.String())
	}
}

func TestWithMetricsRequiresConfiguredToken(t *testing.T) {
	handler := WithMetrics(http.NewServeMux(), "")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("metrics status without a configured token = %d, want %d", response.Code, http.StatusServiceUnavailable)
	}
}

func TestWithMetricsBoundsUnknownMethodLabels(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(http.ResponseWriter, *http.Request) {})
	handler := WithMetrics(mux, "metrics-secret")

	for _, method := range []string{"CUSTOM-ONE", "CUSTOM-TWO"} {
		request := httptest.NewRequest(method, "/", nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
	}

	request := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	request.Header.Set("Authorization", "Bearer metrics-secret")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	body := response.Body.String()
	if !strings.Contains(body, `http_server_requests_total{method="OTHER",route="/",status="200"} 2`) ||
		strings.Contains(body, "CUSTOM-ONE") || strings.Contains(body, "CUSTOM-TWO") {
		t.Fatalf("unknown methods were not bounded into one metric label: %s", body)
	}
}

func TestWithMetricsPreservesReverseProxyErrorStatus(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		Error(w, http.StatusForbidden, "forbidden")
	}))
	defer upstream.Close()
	target, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.Handle("/", httputil.NewSingleHostReverseProxy(target))
	handler := Correlation(WithMetrics(mux, "metrics-secret"))
	gateway := httptest.NewServer(handler)
	defer gateway.Close()
	request, err := http.NewRequest(http.MethodPost, gateway.URL+"/v1/products", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Expect", "100-continue")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("proxied status = %d, want %d", response.StatusCode, http.StatusForbidden)
	}
}

func TestWithPoolMetricsExportsPoolStatsOnAuthenticatedEndpoint(t *testing.T) {
	t.Setenv("DB_POOL_MAX_CONNS", "6")
	t.Setenv("DB_POOL_MIN_CONNS", "0")
	pool, err := dbx.NewPool(context.Background(), "postgres://localhost/shopclass?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	handler := WithPoolMetrics(http.NewServeMux(), "metrics-secret", pool)
	request := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	request.Header.Set("Authorization", "Bearer metrics-secret")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK ||
		!strings.Contains(response.Body.String(), "db_pool_max_conns 6") ||
		!strings.Contains(response.Body.String(), "db_pool_acquire_duration_seconds_total") {
		t.Fatalf("pool metrics missing: status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestWithPoolAndOutboxMetricsFailsScrapeWhenOutboxQueryFails(t *testing.T) {
	t.Setenv("DB_POOL_MAX_CONNS", "6")
	t.Setenv("DB_POOL_MIN_CONNS", "0")
	pool, err := dbx.NewPool(context.Background(), "postgres://localhost/shopclass?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	handler := WithPoolAndOutboxMetrics(http.NewServeMux(), "metrics-secret", pool)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	request := httptest.NewRequest(http.MethodGet, "/metrics", nil).WithContext(ctx)
	request.Header.Set("Authorization", "Bearer metrics-secret")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable ||
		strings.Contains(response.Body.String(), "db_pool_max_conns") {
		t.Fatalf("failed outbox collection returned partial metrics: status=%d body=%s", response.Code, response.Body.String())
	}
}
