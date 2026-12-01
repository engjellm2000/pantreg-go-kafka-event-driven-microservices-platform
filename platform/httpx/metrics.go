package httpx

import (
	"bytes"
	"context"
	"crypto/subtle"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopclass/commerce/platform/observability"
)

type metricRouteKey struct{}

type requestMetricKey struct {
	method string
	route  string
	status int
}

type requestMetric struct {
	count       uint64
	durationSum float64
	buckets     []uint64
}

type requestMetrics struct {
	mu     sync.RWMutex
	series map[requestMetricKey]*requestMetric
}

var durationBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

// WithMetrics adds low-cardinality HTTP request counters and latency
// histograms. The Prometheus endpoint is available only with a configured
// bearer token and is excluded from the measurements it exposes.
func WithMetrics(next http.Handler, bearerToken string) http.Handler {
	return withMetrics(next, bearerToken, nil)
}

func WithPoolMetrics(next http.Handler, bearerToken string, pool *pgxpool.Pool) http.Handler {
	return withMetrics(next, bearerToken, func(_ context.Context, w io.Writer) error {
		writePoolMetrics(w, pool.Stat())
		return nil
	})
}

func WithPoolAndOutboxMetrics(next http.Handler, bearerToken string, pool *pgxpool.Pool) http.Handler {
	return withMetrics(next, bearerToken, func(ctx context.Context, w io.Writer) error {
		writePoolMetrics(w, pool.Stat())

		queryCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()

		var pending int64
		var oldestAgeSeconds float64
		err := pool.QueryRow(queryCtx, `SELECT COUNT(*),
			COALESCE(EXTRACT(EPOCH FROM now() - MIN(occurred_at)), 0)
			FROM outbox WHERE published_at IS NULL`).Scan(&pending, &oldestAgeSeconds)
		if err != nil {
			return fmt.Errorf("collect outbox metrics: %w", err)
		}

		fmt.Fprintln(w, "# HELP outbox_pending_events Number of unpublished outbox records.")
		fmt.Fprintln(w, "# TYPE outbox_pending_events gauge")
		fmt.Fprintf(w, "outbox_pending_events %d\n", pending)
		fmt.Fprintln(w, "# HELP outbox_oldest_pending_seconds Age of the oldest unpublished outbox record.")
		fmt.Fprintln(w, "# TYPE outbox_oldest_pending_seconds gauge")
		fmt.Fprintf(w, "outbox_oldest_pending_seconds %g\n", oldestAgeSeconds)
		return nil
	})
}

// Gauge is a business metric computed by a SQL query returning (label, value)
// rows; Label names the single label ("" for an unlabelled gauge).
type Gauge struct {
	Name, Help, Label, Query string
}

// WithServiceMetrics adds pool, outbox and service-specific gauges.
func WithServiceMetrics(next http.Handler, bearerToken string, pool *pgxpool.Pool, gauges ...Gauge) http.Handler {
	return withMetrics(next, bearerToken, func(ctx context.Context, w io.Writer) error {
		writePoolMetrics(w, pool.Stat())
		queryCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		var pending int64
		var oldest float64
		if err := pool.QueryRow(queryCtx, `SELECT COUNT(*),COALESCE(EXTRACT(EPOCH FROM now()-MIN(occurred_at)),0)
			FROM outbox WHERE published_at IS NULL`).Scan(&pending, &oldest); err != nil {
			return fmt.Errorf("collect outbox metrics: %w", err)
		}
		fmt.Fprintln(w, "# HELP outbox_pending_events Number of unpublished outbox records.")
		fmt.Fprintln(w, "# TYPE outbox_pending_events gauge")
		fmt.Fprintf(w, "outbox_pending_events %d\n", pending)
		fmt.Fprintln(w, "# HELP outbox_oldest_pending_seconds Age of the oldest unpublished outbox record.")
		fmt.Fprintln(w, "# TYPE outbox_oldest_pending_seconds gauge")
		fmt.Fprintf(w, "outbox_oldest_pending_seconds %g\n", oldest)
		for _, gauge := range gauges {
			rows, err := pool.Query(queryCtx, gauge.Query)
			if err != nil {
				return fmt.Errorf("collect %s: %w", gauge.Name, err)
			}
			fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s gauge\n", gauge.Name, gauge.Help, gauge.Name)
			for rows.Next() {
				var label string
				var value float64
				if err := rows.Scan(&label, &value); err != nil {
					rows.Close()
					return err
				}
				if gauge.Label == "" {
					fmt.Fprintf(w, "%s %g\n", gauge.Name, value)
				} else {
					fmt.Fprintf(w, "%s{%s=%q} %g\n", gauge.Name, gauge.Label, label, value)
				}
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}
		return nil
	})
}

func withMetrics(next http.Handler, bearerToken string, writeAdditional func(context.Context, io.Writer) error) http.Handler {
	metrics := &requestMetrics{series: make(map[requestMetricKey]*requestMetric)}
	mux, _ := next.(*http.ServeMux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/metrics" {
			if r.Method != http.MethodGet {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if bearerToken == "" {
				http.Error(w, "metrics authentication is not configured", http.StatusServiceUnavailable)
				return
			}
			scheme, credential, ok := strings.Cut(r.Header.Get("Authorization"), " ")
			if !ok || !strings.EqualFold(scheme, "Bearer") ||
				subtle.ConstantTimeCompare([]byte(credential), []byte(bearerToken)) != 1 {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			var additional bytes.Buffer
			if writeAdditional != nil {
				if err := writeAdditional(r.Context(), &additional); err != nil {
					http.Error(w, "metrics unavailable", http.StatusServiceUnavailable)
					return
				}
			}
			w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
			metrics.writePrometheus(w)
			writeEventBusMetrics(w)
			_, _ = io.Copy(w, &additional)
			return
		}

		route := "unmatched"
		if mux != nil {
			if _, pattern := mux.Handler(r); pattern != "" {
				route = pattern
			}
		}
		routeLabel := &route
		requestContext := context.WithValue(r.Context(), metricRouteKey{}, routeLabel)
		recorder := &statusRecorder{ResponseWriter: w}
		started := time.Now()
		next.ServeHTTP(recorder, r.WithContext(requestContext))
		status := recorder.status
		if status == 0 {
			status = http.StatusOK
		}
		duration := time.Since(started)
		metrics.record(normalizeMethod(r.Method), *routeLabel, status, duration.Seconds())
		logRequest(r, normalizeMethod(r.Method), *routeLabel, status, duration)
	})
}

func logRequest(r *http.Request, method, route string, status int, duration time.Duration) {
	service := strings.TrimSpace(os.Getenv("SHOPCLASS_SERVICE"))
	if service == "" {
		service = filepath.Base(os.Args[0])
	}
	logRequestWith(slog.Default(), r, method, route, status, duration, service)
}

func logRequestWith(logger *slog.Logger, r *http.Request, method, route string, status int, duration time.Duration, service string) {
	if route == "GET /readyz" || route == "GET /livez" || route == "GET /healthz" {
		return
	}
	attributes := []any{
		"service", service,
		"method", method,
		"route", route,
		"status_code", status,
		"duration_ms", float64(duration) / float64(time.Millisecond),
	}
	if correlationID := CorrelationID(r); correlationID != "" {
		attributes = append(attributes, "correlation_id", correlationID)
	}
	if traceID := TraceID(r); traceID != "" {
		attributes = append(attributes, "trace_id", traceID)
	}
	logger.Info("http request", attributes...)
}

func normalizeMethod(method string) string {
	switch method {
	case http.MethodConnect, http.MethodDelete, http.MethodGet, http.MethodHead,
		http.MethodOptions, http.MethodPatch, http.MethodPost, http.MethodPut, http.MethodTrace:
		return method
	default:
		return "OTHER"
	}
}

func writeEventBusMetrics(w io.Writer) {
	fmt.Fprintln(w, "# HELP eventbus_dlq_messages_published_total Total messages successfully published to a dead-letter topic by this process.")
	fmt.Fprintln(w, "# TYPE eventbus_dlq_messages_published_total counter")
	fmt.Fprintf(w, "eventbus_dlq_messages_published_total %d\n", observability.DLQMessagesPublished())
	fmt.Fprintln(w, "# HELP eventbus_consumer_retries_total Transient consumer handler failures retried by this process.")
	fmt.Fprintln(w, "# TYPE eventbus_consumer_retries_total counter")
	fmt.Fprintf(w, "eventbus_consumer_retries_total %d\n", observability.ConsumerRetries())
	fmt.Fprintln(w, "# HELP eventbus_consumer_batch_fallbacks_total Consumer batches rolled back and replayed message by message.")
	fmt.Fprintln(w, "# TYPE eventbus_consumer_batch_fallbacks_total counter")
	fmt.Fprintf(w, "eventbus_consumer_batch_fallbacks_total %d\n", observability.BatchFallbacks())
	stats := observability.ConsumerStatsSnapshot()
	if len(stats) == 0 {
		return
	}
	groups := make([]string, 0, len(stats))
	for group := range stats {
		groups = append(groups, group)
	}
	sort.Strings(groups)
	series := []struct {
		name, help string
		value      func(observability.ConsumerStats) string
	}{
		{"eventbus_consumer_handled_total", "Messages handled per consumer group.",
			func(s observability.ConsumerStats) string { return strconv.FormatUint(s.Handled, 10) }},
		{"eventbus_consumer_handler_seconds_total", "Seconds spent in handlers per consumer group.",
			func(s observability.ConsumerStats) string { return strconv.FormatFloat(s.HandlerSeconds, 'g', -1, 64) }},
		{"eventbus_consumer_delay_seconds_total", "Seconds from broker append to handler start per consumer group (includes partition queueing).",
			func(s observability.ConsumerStats) string { return strconv.FormatFloat(s.DelaySeconds, 'g', -1, 64) }},
	}
	for _, metric := range series {
		fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s counter\n", metric.name, metric.help, metric.name)
		for _, group := range groups {
			fmt.Fprintf(w, "%s{group=%q} %s\n", metric.name, group, metric.value(stats[group]))
		}
	}
}

func writePoolMetrics(w io.Writer, stats *pgxpool.Stat) {
	fmt.Fprintln(w, "# HELP db_pool_max_conns Maximum connections configured for the PostgreSQL pool.")
	fmt.Fprintln(w, "# TYPE db_pool_max_conns gauge")
	fmt.Fprintf(w, "db_pool_max_conns %d\n", stats.MaxConns())
	fmt.Fprintln(w, "# HELP db_pool_total_conns Current total PostgreSQL pool connections.")
	fmt.Fprintln(w, "# TYPE db_pool_total_conns gauge")
	fmt.Fprintf(w, "db_pool_total_conns %d\n", stats.TotalConns())
	fmt.Fprintln(w, "# HELP db_pool_acquired_conns Current acquired PostgreSQL pool connections.")
	fmt.Fprintln(w, "# TYPE db_pool_acquired_conns gauge")
	fmt.Fprintf(w, "db_pool_acquired_conns %d\n", stats.AcquiredConns())
	fmt.Fprintln(w, "# HELP db_pool_idle_conns Current idle PostgreSQL pool connections.")
	fmt.Fprintln(w, "# TYPE db_pool_idle_conns gauge")
	fmt.Fprintf(w, "db_pool_idle_conns %d\n", stats.IdleConns())
	fmt.Fprintln(w, "# HELP db_pool_acquire_count_total Total connection acquisitions.")
	fmt.Fprintln(w, "# TYPE db_pool_acquire_count_total counter")
	fmt.Fprintf(w, "db_pool_acquire_count_total %d\n", stats.AcquireCount())
	fmt.Fprintln(w, "# HELP db_pool_acquire_duration_seconds_total Total time waiting for pool connections.")
	fmt.Fprintln(w, "# TYPE db_pool_acquire_duration_seconds_total counter")
	fmt.Fprintf(w, "db_pool_acquire_duration_seconds_total %g\n", stats.AcquireDuration().Seconds())
	fmt.Fprintln(w, "# HELP db_pool_empty_acquire_count_total Acquisitions that waited for a connection.")
	fmt.Fprintln(w, "# TYPE db_pool_empty_acquire_count_total counter")
	fmt.Fprintf(w, "db_pool_empty_acquire_count_total %d\n", stats.EmptyAcquireCount())
}

// SetMetricRoute replaces the matched ServeMux pattern with a stable route
// label when a handler dispatches requests dynamically.
func SetMetricRoute(r *http.Request, route string) {
	if route == "" || r == nil {
		return
	}
	if label, ok := r.Context().Value(metricRouteKey{}).(*string); ok {
		*label = route
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (w *statusRecorder) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	if status >= 100 && status < 200 && status != http.StatusSwitchingProtocols {
		w.ResponseWriter.WriteHeader(status)
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusRecorder) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(body)
}

func (w *statusRecorder) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (m *requestMetrics) record(method, route string, status int, duration float64) {
	key := requestMetricKey{method: method, route: route, status: status}
	m.mu.Lock()
	defer m.mu.Unlock()
	metric := m.series[key]
	if metric == nil {
		metric = &requestMetric{buckets: make([]uint64, len(durationBuckets))}
		m.series[key] = metric
	}
	metric.count++
	metric.durationSum += duration
	for i, bound := range durationBuckets {
		if duration <= bound {
			metric.buckets[i]++
		}
	}
}

func (m *requestMetrics) writePrometheus(w http.ResponseWriter) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	keys := make([]requestMetricKey, 0, len(m.series))
	for key := range m.series {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		left, right := keys[i], keys[j]
		if left.route != right.route {
			return left.route < right.route
		}
		if left.method != right.method {
			return left.method < right.method
		}
		return left.status < right.status
	})

	fmt.Fprintln(w, "# HELP http_server_requests_total Total HTTP requests handled.")
	fmt.Fprintln(w, "# TYPE http_server_requests_total counter")
	for _, key := range keys {
		metric := m.series[key]
		fmt.Fprintf(w, "http_server_requests_total{method=%s,route=%s,status=%s} %d\n",
			strconv.Quote(key.method), strconv.Quote(key.route), strconv.Quote(strconv.Itoa(key.status)), metric.count)
	}
	fmt.Fprintln(w, "# HELP http_server_request_duration_seconds HTTP request duration in seconds.")
	fmt.Fprintln(w, "# TYPE http_server_request_duration_seconds histogram")
	for _, key := range keys {
		metric := m.series[key]
		labels := fmt.Sprintf("method=%s,route=%s,status=%s",
			strconv.Quote(key.method), strconv.Quote(key.route), strconv.Quote(strconv.Itoa(key.status)))
		for i, bound := range durationBuckets {
			fmt.Fprintf(w, "http_server_request_duration_seconds_bucket{%s,le=%s} %d\n",
				labels, strconv.Quote(strconv.FormatFloat(bound, 'f', -1, 64)), metric.buckets[i])
		}
		fmt.Fprintf(w, "http_server_request_duration_seconds_bucket{%s,le=\"+Inf\"} %d\n", labels, metric.count)
		fmt.Fprintf(w, "http_server_request_duration_seconds_sum{%s} %s\n", labels, strconv.FormatFloat(metric.durationSum, 'f', -1, 64))
		fmt.Fprintf(w, "http_server_request_duration_seconds_count{%s} %d\n", labels, metric.count)
	}
}
