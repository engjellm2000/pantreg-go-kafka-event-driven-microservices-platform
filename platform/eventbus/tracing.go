package eventbus

import (
	"context"
	"encoding/json"

	"github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/shopclass/commerce/platform/tracing"
)

var consumerTracer = tracing.Tracer("github.com/shopclass/commerce/platform/eventbus")

// startConsumeSpan opens a consumer span for one message. The span joins the
// trace named by the event's correlation ID, so every saga step of an order
// appears in the trace of the request that placed it.
func startConsumeSpan(ctx context.Context, topic, group string, message kafka.Message) (context.Context, trace.Span) {
	var envelope struct {
		ID            string `json:"id"`
		Type          string `json:"type"`
		CorrelationID string `json:"correlationId"`
	}
	_ = json.Unmarshal(message.Value, &envelope)
	ctx = tracing.ContextForCorrelation(ctx, envelope.CorrelationID)
	name := "consume " + topic
	if envelope.Type != "" {
		name = "consume " + envelope.Type
	}
	return consumerTracer.Start(ctx, name,
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(
			attribute.String("messaging.system", "kafka"),
			attribute.String("messaging.destination.name", topic),
			attribute.String("messaging.consumer.group.name", group),
			attribute.Int("messaging.kafka.destination.partition", message.Partition),
			attribute.Int64("messaging.kafka.offset", message.Offset),
			attribute.String("messaging.message.id", envelope.ID),
			attribute.String("shopclass.event.type", envelope.Type),
			attribute.String("shopclass.correlation_id", envelope.CorrelationID),
		))
}

func endConsumeSpan(span trace.Span, attempts int, handlerErr error) {
	span.SetAttributes(attribute.Int("shopclass.attempts", attempts))
	if handlerErr != nil {
		span.SetAttributes(attribute.Bool("shopclass.dead_lettered", true))
		span.RecordError(handlerErr)
		span.SetStatus(codes.Error, handlerErr.Error())
	}
	span.End()
}
