// Package grpcx contains the small amount of shared transport setup used by
// internal Go-to-Go RPCs. Public APIs remain REST; this package is private
// service plumbing and uses an explicit JSON codec for the first migration.
package grpcx

import (
	"context"
	"encoding/json"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/encoding"
)

type JSONCodec struct{}

func (JSONCodec) Name() string                       { return "json" }
func (JSONCodec) Marshal(v any) ([]byte, error)      { return json.Marshal(v) }
func (JSONCodec) Unmarshal(data []byte, v any) error { return json.Unmarshal(data, v) }

func init() { encoding.RegisterCodec(JSONCodec{}) }

// NewServer returns a gRPC server with the JSON codec and tracing.
func NewServer() *grpc.Server {
	return grpc.NewServer(grpc.ForceServerCodec(JSONCodec{}), grpc.ChainUnaryInterceptor(unaryServerTracing))
}

func ListenAndServe(ctx context.Context, addr string, register func(*grpc.Server)) error {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	server := NewServer()
	register(server)
	go func() { <-ctx.Done(); server.GracefulStop() }()
	return server.Serve(listener)
}

func Dial(ctx context.Context, target string) (*grpc.ClientConn, error) {
	return grpc.DialContext(ctx, target, grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(grpc.ForceCodec(JSONCodec{})), grpc.WithChainUnaryInterceptor(unaryClientTracing))
}
