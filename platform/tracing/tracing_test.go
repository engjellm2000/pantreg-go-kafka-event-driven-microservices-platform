package tracing

import (
	"context"
	"crypto/rand"
	"testing"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

func TestTraceIDFromCorrelation(t *testing.T) {
	if _, ok := TraceIDFromCorrelation("0123456789abcdef0123456789abcdef"); !ok {
		t.Fatal("valid 32-hex correlation ID rejected")
	}
	for _, bad := range []string{"", "abc", "00000000000000000000000000000000", "zz23456789abcdef0123456789abcdef"} {
		if _, ok := TraceIDFromCorrelation(bad); ok {
			t.Fatalf("%q accepted as a trace ID", bad)
		}
	}
}

// A consumer span started for a saga event lands in the trace named by the
// event's correlation ID; without one it gets a fresh random trace.
func TestRootSpansJoinTheCorrelationTrace(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder), sdktrace.WithIDGenerator(correlationIDs{}))
	tracer := tp.Tracer("test")
	const correlation = "4bf92f3577b34da6a3ce929d0e0e4736"

	ctx := ContextForCorrelation(context.Background(), correlation)
	_, span := tracer.Start(ctx, "consume")
	span.End()
	_, other := tracer.Start(context.Background(), "unrelated")
	other.End()

	spans := recorder.Ended()
	if got := spans[0].SpanContext().TraceID().String(); got != correlation {
		t.Fatalf("consumer span trace = %s, want %s", got, correlation)
	}
	if spans[0].Parent().IsValid() {
		t.Fatal("consumer span should be a root span, not a child of an invented parent")
	}
	if spans[1].SpanContext().TraceID().String() == correlation || !spans[1].SpanContext().TraceID().IsValid() {
		t.Fatal("span without a correlation ID should get its own random trace")
	}
	// An existing span wins over the correlation ID.
	parentCtx, parent := tracer.Start(context.Background(), "http")
	if ContextForCorrelation(parentCtx, correlation) != parentCtx {
		t.Fatal("context with an active span was modified")
	}
	parent.End()
	_ = trace.SpanFromContext(parentCtx)
}

// Every service makes the same decision for a trace ID, even when the
// storefront proxy marked the incoming trace as sampled.
func TestSamplerDecidesByTraceIDEverywhere(t *testing.T) {
	sampler := Sampler(0.5)
	kept := 0
	for i := 0; i < 400; i++ {
		var id trace.TraceID
		_, _ = rand.Read(id[:])
		remote := trace.ContextWithRemoteSpanContext(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{
			TraceID: id, SpanID: trace.SpanID{1}, TraceFlags: trace.FlagsSampled, Remote: true,
		}))
		fromProxy := sampler.ShouldSample(sdktrace.SamplingParameters{ParentContext: remote, TraceID: id}).Decision
		asRoot := sampler.ShouldSample(sdktrace.SamplingParameters{ParentContext: context.Background(), TraceID: id}).Decision
		if fromProxy != asRoot {
			t.Fatalf("trace %s: decision differs between services", id)
		}
		if asRoot == sdktrace.RecordAndSample {
			kept++
		}
	}
	if kept < 100 || kept > 300 {
		t.Fatalf("kept %d of 400 at ratio 0.5", kept)
	}
	if Sampler(1).ShouldSample(sdktrace.SamplingParameters{ParentContext: context.Background(), TraceID: trace.TraceID{1}}).Decision != sdktrace.RecordAndSample {
		t.Fatal("ratio 1 dropped a trace")
	}
}
