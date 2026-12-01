package eventbus

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/tracing"
)

// An event carries the producing span as its traceparent; the consumer span
// becomes that span's child, in the same trace. An event without one (older
// producer) still yields a valid consumer span.
func TestConsumeSpanNestsUnderProducer(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	t.Cleanup(func() { otel.SetTracerProvider(previous) })

	// The request that placed the order runs in its correlation ID's trace.
	correlationTrace, _ := tracing.TraceIDFromCorrelation("4bf92f3577b34da6a3ce929d0e0e4736")
	requestCtx := trace.ContextWithRemoteSpanContext(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: correlationTrace, SpanID: trace.SpanID{1}, TraceFlags: trace.FlagsSampled, Remote: true,
	}))
	producerCtx, producer := tp.Tracer("test").Start(requestCtx, "POST /v1/checkouts")
	event := contracts.NewEvent(producerCtx, contracts.OrderPlaced, "orders", "order", "o1",
		"4bf92f3577b34da6a3ce929d0e0e4736", "", contracts.OrderPlacedData{OrderID: "o1"}, time.Now())
	producer.End()
	if event.Traceparent == "" {
		t.Fatal("event built inside a span has no traceparent")
	}
	raw, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}

	_, consumer := startConsumeSpan(context.Background(), "commerce.orders.v1", "fraud", kafka.Message{Value: raw})
	endConsumeSpan(consumer, 1, nil)

	got := consumer.SpanContext()
	if got.TraceID() != producer.SpanContext().TraceID() {
		t.Fatalf("consumer trace = %s, want producer trace %s", got.TraceID(), producer.SpanContext().TraceID())
	}
	ended := recorder.Ended()
	last := ended[len(ended)-1]
	if last.Parent().SpanID() != producer.SpanContext().SpanID() {
		t.Fatalf("consumer parent = %s, want producer span %s", last.Parent().SpanID(), producer.SpanContext().SpanID())
	}
	if last.Name() != "consume "+contracts.OrderPlaced {
		t.Fatalf("span name = %q", last.Name())
	}

	// A producer in another trace than the correlation is linked, not parented.
	otherCtx, other := tp.Tracer("test").Start(context.Background(), "POST /v1/admin")
	foreign := contracts.NewEvent(otherCtx, contracts.OrderPlaced, "orders", "order", "o3",
		"4bf92f3577b34da6a3ce929d0e0e4736", "", contracts.OrderPlacedData{OrderID: "o3"}, time.Now())
	other.End()
	raw, _ = json.Marshal(foreign)
	_, linked := startConsumeSpan(context.Background(), "commerce.orders.v1", "fraud", kafka.Message{Value: raw})
	endConsumeSpan(linked, 1, nil)
	ended = recorder.Ended()
	last = ended[len(ended)-1]
	if last.Parent().IsValid() || len(last.Links()) != 1 || last.Links()[0].SpanContext.SpanID() != other.SpanContext().SpanID() {
		t.Fatalf("foreign producer: parent=%v links=%d, want no parent and one link", last.Parent().IsValid(), len(last.Links()))
	}

	legacy := contracts.NewEvent(context.Background(), contracts.OrderPlaced, "orders", "order", "o2",
		"4bf92f3577b34da6a3ce929d0e0e4736", "", contracts.OrderPlacedData{OrderID: "o2"}, time.Now())
	if legacy.Traceparent != "" {
		t.Fatalf("event built without a span has traceparent %q", legacy.Traceparent)
	}
	raw, _ = json.Marshal(legacy)
	_, root := startConsumeSpan(context.Background(), "commerce.orders.v1", "fraud", kafka.Message{Value: raw})
	endConsumeSpan(root, 1, nil)
	if !root.SpanContext().IsValid() {
		t.Fatal("event without traceparent produced no span")
	}
}
