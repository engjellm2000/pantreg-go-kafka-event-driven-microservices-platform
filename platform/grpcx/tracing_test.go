package grpcx

import (
	"context"
	"net"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

type echo struct{ Fail bool }

// The server span continues the client's trace as its child, and a failed
// call marks both spans as errors.
func TestUnaryTracingPropagatesTrace(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	previousTP, previousProp := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() { otel.SetTracerProvider(previousTP); otel.SetTextMapPropagator(previousProp) })

	var handlerSpan trace.SpanContext
	listener := bufconn.Listen(1 << 20)
	server := NewServer()
	server.RegisterService(&grpc.ServiceDesc{
		ServiceName: "test.Echo",
		HandlerType: (*any)(nil),
		Methods: []grpc.MethodDesc{{MethodName: "Say", Handler: func(_ any, ctx context.Context, decode func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
			var in echo
			if err := decode(&in); err != nil {
				return nil, err
			}
			run := func(ctx context.Context, req any) (any, error) {
				handlerSpan = trace.SpanContextFromContext(ctx)
				if req.(*echo).Fail {
					return nil, status.Error(codes.FailedPrecondition, "quote used")
				}
				return req, nil
			}
			return interceptor(ctx, &in, &grpc.UnaryServerInfo{FullMethod: "/test.Echo/Say"}, run)
		}}},
	}, struct{}{})
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(grpc.ForceCodec(JSONCodec{})), grpc.WithChainUnaryInterceptor(unaryClientTracing))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	requestCtx, request := tp.Tracer("test").Start(context.Background(), "POST /v1/checkouts")
	if err := conn.Invoke(requestCtx, "/test.Echo/Say", &echo{}, &echo{}); err != nil {
		t.Fatal(err)
	}
	if err := conn.Invoke(requestCtx, "/test.Echo/Say", &echo{Fail: true}, &echo{}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("err = %v", err)
	}
	request.End()

	byName := map[string][]sdktrace.ReadOnlySpan{}
	for _, span := range recorder.Ended() {
		byName[span.Name()] = append(byName[span.Name()], span)
	}
	clients, servers := byName["call test.Echo/Say"], byName["test.Echo/Say"]
	if len(clients) != 2 || len(servers) != 2 {
		t.Fatalf("spans: %v", byName)
	}
	if clients[0].Parent().SpanID() != request.SpanContext().SpanID() {
		t.Fatal("client span is not a child of the request")
	}
	if servers[0].Parent().SpanID() != clients[0].SpanContext().SpanID() || !servers[0].Parent().IsRemote() {
		t.Fatal("server span does not continue the client span")
	}
	if handlerSpan.TraceID() != request.SpanContext().TraceID() {
		t.Fatal("handler context is not in the caller's trace")
	}
	if clients[1].Status().Code.String() != "Error" || servers[1].Status().Code.String() != "Error" {
		t.Fatal("failed call not marked as error")
	}
}
