package httpx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"

	"go.opentelemetry.io/otel/trace"
)

type correlationKey struct{}
type traceKey struct{}

const maxCorrelationIDLength = 128

func validTraceparent(value string) bool {
	parts := strings.Split(value, "-")
	if len(parts) != 4 || parts[0] != "00" || len(parts[1]) != 32 || len(parts[2]) != 16 || len(parts[3]) != 2 {
		return false
	}
	for _, part := range []string{parts[1], parts[2], parts[3]} {
		for _, char := range part {
			if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f')) {
				return false
			}
		}
	}
	if strings.Trim(parts[1], "0") == "" || strings.Trim(parts[2], "0") == "" {
		return false
	}
	return true
}

func randomHex(size int) string {
	bytes := make([]byte, size)
	_, _ = rand.Read(bytes)
	return hex.EncodeToString(bytes)
}

func traceparentForRequest(r *http.Request) string {
	inbound := r.Header.Get("Traceparent")
	if validTraceparent(inbound) {
		parts := strings.Split(inbound, "-")
		return "00-" + parts[1] + "-" + randomHex(8) + "-" + parts[3]
	}
	return "00-" + randomHex(16) + "-" + randomHex(8) + "-01"
}

func validCorrelationID(id string) bool {
	if id == "" || len(id) > maxCorrelationIDLength {
		return false
	}
	for _, char := range id {
		if (char >= 'a' && char <= 'z') ||
			(char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') ||
			char == '-' || char == '_' || char == '.' || char == ':' {
			continue
		}
		return false
	}
	return true
}

func Correlation(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		span := trace.SpanContextFromContext(r.Context())
		id := r.Header.Get("X-Correlation-ID")
		if !validCorrelationID(id) {
			if span.IsValid() {
				// A new flow: its correlation ID is the trace ID, so the Kafka
				// steps it triggers join this trace (see platform/tracing).
				id = span.TraceID().String()
			} else {
				b := make([]byte, 16)
				_, _ = rand.Read(b)
				id = hex.EncodeToString(b)
			}
		}
		r.Header.Set("X-Correlation-ID", id)
		w.Header().Set("X-Correlation-ID", id)
		traceparent := traceparentForRequest(r)
		if span.IsValid() {
			// Log the same trace and span IDs the tracer exports.
			traceparent = spanTraceparent(span)
		}
		r.Header.Set("Traceparent", traceparent)
		w.Header().Set("Traceparent", traceparent)
		ctx := context.WithValue(r.Context(), correlationKey{}, id)
		ctx = context.WithValue(ctx, traceKey{}, traceparent)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// CorrelationID returns the request correlation identifier established by the
// middleware. It falls back to the inbound header for handlers used without
// the middleware (for example, in focused tests).
func CorrelationID(r *http.Request) string {
	if r == nil {
		return ""
	}
	if id, ok := r.Context().Value(correlationKey{}).(string); ok {
		return id
	}
	return r.Header.Get("X-Correlation-ID")
}

func Traceparent(r *http.Request) string {
	if r == nil {
		return ""
	}
	if value, ok := r.Context().Value(traceKey{}).(string); ok {
		return value
	}
	return r.Header.Get("Traceparent")
}

func TraceID(r *http.Request) string {
	traceparent := Traceparent(r)
	if !validTraceparent(traceparent) {
		return ""
	}
	return strings.Split(traceparent, "-")[1]
}

func Liveness(w http.ResponseWriter, _ *http.Request) {
	JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func JSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func Error(w http.ResponseWriter, status int, message string) {
	JSON(w, status, map[string]string{"error": message})
}

// IsPlatformAdmin reports whether a gateway-verified role may perform
// platform administration. Identity returns only the caller's highest role,
// so SUPER_ADMIN must be accepted everywhere ADMIN is.
func IsPlatformAdmin(role string) bool {
	return role == "ADMIN" || role == "SUPER_ADMIN"
}
