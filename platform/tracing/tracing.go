// Package tracing sets up OpenTelemetry for a service and ties traces to the
// marketplace's correlation IDs.
//
// Export is opt-in: with OTEL_EXPORTER_OTLP_ENDPOINT unset (tests, local runs
// without a collector) nothing is exported and spans cost almost nothing.
// Standard OTEL_* variables (OTEL_TRACES_SAMPLER, OTEL_TRACES_SAMPLER_ARG,
// OTEL_EXPORTER_OTLP_HEADERS, ...) are honoured by the SDK.
//
// An order travels through many services over Kafka, and its 32-hex
// correlation ID travels with it in every event. Using that ID as the trace
// ID (see ContextForCorrelation) puts the HTTP request that placed the order
// and every saga step that follows into one trace.
package tracing

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"os"
	"sync"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

var (
	once     sync.Once
	provider *sdktrace.TracerProvider
)

// Init configures the global tracer provider and W3C propagation once per
// process. Safe to call repeatedly; later calls are no-ops.
func Init(serviceName string) {
	once.Do(func() {
		otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))
		if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" && os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") == "" {
			return
		}
		exporter, err := otlptracehttp.New(context.Background())
		if err != nil {
			slog.Warn("tracing disabled: could not create OTLP exporter", "error", err)
			return
		}
		res := resource.NewSchemaless(attribute.String("service.name", serviceName))
		provider = sdktrace.NewTracerProvider(
			sdktrace.WithBatcher(exporter, sdktrace.WithBatchTimeout(2*time.Second)),
			sdktrace.WithResource(res),
			sdktrace.WithIDGenerator(correlationIDs{}),
		)
		otel.SetTracerProvider(provider)
		slog.Info("tracing enabled", "service", serviceName)
	})
}

// Shutdown flushes buffered spans; call it when the process stops.
func Shutdown(ctx context.Context) {
	if provider != nil {
		_ = provider.Shutdown(ctx)
	}
}

// Tracer returns the named tracer from the global provider (a no-op tracer
// until Init configures export).
func Tracer(name string) trace.Tracer {
	return otel.Tracer(name)
}

// TraceIDFromCorrelation interprets a 32-hex correlation ID as a trace ID.
func TraceIDFromCorrelation(correlationID string) (trace.TraceID, bool) {
	var id trace.TraceID
	if len(correlationID) != 32 {
		return id, false
	}
	if _, err := hex.Decode(id[:], []byte(correlationID)); err != nil || !id.IsValid() {
		return trace.TraceID{}, false
	}
	return id, true
}

type correlationTraceKey struct{}

// ContextForCorrelation marks ctx so that a root span started from it uses
// the correlation ID as its trace ID, joining the trace of the request that
// began the flow (for example a Kafka consumer handling a saga event). ctx is
// returned unchanged when it already carries a span or the ID is not 32 hex.
func ContextForCorrelation(ctx context.Context, correlationID string) context.Context {
	if trace.SpanContextFromContext(ctx).IsValid() {
		return ctx
	}
	traceID, ok := TraceIDFromCorrelation(correlationID)
	if !ok {
		return ctx
	}
	return context.WithValue(ctx, correlationTraceKey{}, traceID)
}

// correlationIDs is the SDK ID generator: root spans take the correlation
// trace ID from the context when one is set, otherwise a random one.
type correlationIDs struct{}

func (correlationIDs) NewIDs(ctx context.Context) (trace.TraceID, trace.SpanID) {
	traceID, ok := ctx.Value(correlationTraceKey{}).(trace.TraceID)
	if !ok || !traceID.IsValid() {
		_, _ = rand.Read(traceID[:])
	}
	return traceID, newSpanID()
}

func (correlationIDs) NewSpanID(context.Context, trace.TraceID) trace.SpanID {
	return newSpanID()
}

func newSpanID() trace.SpanID {
	var id trace.SpanID
	for !id.IsValid() {
		_, _ = rand.Read(id[:])
	}
	return id
}
