package grpcx

import (
	"context"
	"strings"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/shopclass/commerce/platform/tracing"
)

var tracer = tracing.Tracer("github.com/shopclass/commerce/platform/grpcx")

// metadataCarrier adapts gRPC metadata to the OpenTelemetry propagator, so
// the W3C traceparent travels as the "traceparent" metadata key.
type metadataCarrier metadata.MD

func (c metadataCarrier) Get(key string) string {
	if values := metadata.MD(c).Get(key); len(values) > 0 {
		return values[0]
	}
	return ""
}

func (c metadataCarrier) Set(key, value string) { metadata.MD(c).Set(key, value) }

func (c metadataCarrier) Keys() []string {
	keys := make([]string, 0, len(c))
	for key := range c {
		keys = append(keys, key)
	}
	return keys
}

// rpcAttributes splits "/package.Service/Method" into the semantic-convention
// attributes.
func rpcAttributes(fullMethod string) []attribute.KeyValue {
	service, method, _ := strings.Cut(strings.TrimPrefix(fullMethod, "/"), "/")
	return []attribute.KeyValue{
		attribute.String("rpc.system", "grpc"),
		attribute.String("rpc.service", service),
		attribute.String("rpc.method", method),
	}
}

func endRPCSpan(span trace.Span, err error) {
	code := status.Code(err)
	span.SetAttributes(attribute.Int("rpc.grpc.status_code", int(code)))
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, code.String())
	}
	span.End()
}

// unaryClientTracing opens a client span per call and sends its trace context
// in the outgoing metadata.
func unaryClientTracing(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn,
	invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
	ctx, span := tracer.Start(ctx, "call "+strings.TrimPrefix(method, "/"),
		trace.WithSpanKind(trace.SpanKindClient), trace.WithAttributes(rpcAttributes(method)...))
	md, _ := metadata.FromOutgoingContext(ctx)
	md = md.Copy()
	otel.GetTextMapPropagator().Inject(ctx, metadataCarrier(md))
	err := invoker(metadata.NewOutgoingContext(ctx, md), method, req, reply, cc, opts...)
	endRPCSpan(span, err)
	return err
}

// unaryServerTracing continues the caller's trace from the incoming metadata
// and opens a server span around the handler.
func unaryServerTracing(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		ctx = otel.GetTextMapPropagator().Extract(ctx, metadataCarrier(md))
	}
	ctx, span := tracer.Start(ctx, strings.TrimPrefix(info.FullMethod, "/"),
		trace.WithSpanKind(trace.SpanKindServer), trace.WithAttributes(rpcAttributes(info.FullMethod)...))
	response, err := handler(ctx, req)
	endRPCSpan(span, err)
	return response, err
}
