package pricingrpc

import (
	"context"
	"time"

	"google.golang.org/grpc"
)

const fullMethod = "/shopclass.pricing.v1.Pricing/UseQuote"

type UseQuoteRequest struct {
	QuoteID    string `json:"quoteId"`
	CustomerID string `json:"customerId"`
}

type UseQuoteResponse struct {
	Status string `json:"status"`
}

type GetQuoteRequest struct {
	QuoteID    string `json:"quoteId"`
	CustomerID string `json:"customerId"`
}
type QuoteLine struct {
	ProductID    string `json:"productId"`
	Name         string `json:"name,omitempty"`
	Quantity     int    `json:"quantity"`
	UnitMinor    int64  `json:"unitMinor"`
	LineMinor    int64  `json:"lineMinor"`
	MerchantID   string `json:"merchantId,omitempty"`
	MerchantName string `json:"merchantName,omitempty"`
	MerchantType string `json:"merchantType,omitempty"`
	VATRateBps   int64  `json:"vatRateBps,omitempty"`
	VATMinor     int64  `json:"vatMinor,omitempty"`
}
type ShippingLine struct {
	MerchantID string `json:"merchantId"`
	FeeMinor   int64  `json:"feeMinor"`
	VATMinor   int64  `json:"vatMinor"`
}
type GetQuoteResponse struct {
	ID         string      `json:"id"`
	CartID     string      `json:"cartId"`
	CustomerID string      `json:"customerId"`
	Currency   string      `json:"currency"`
	TotalMinor int64       `json:"totalMinor"`
	Status     string      `json:"status"`
	Lines      []QuoteLine `json:"lines"`
	ExpiresAt  time.Time   `json:"expiresAt"`
	// Breakdown (VAT-inclusive amounts). Total = Subtotal + Shipping - Discount.
	SubtotalMinor int64          `json:"subtotalMinor"`
	ShippingMinor int64          `json:"shippingMinor"`
	DiscountMinor int64          `json:"discountMinor"`
	VATMinor      int64          `json:"vatMinor"`
	CouponCode    string         `json:"couponCode,omitempty"`
	Shipping      []ShippingLine `json:"shipping,omitempty"`
}

type Server interface {
	UseQuote(context.Context, *UseQuoteRequest) (*UseQuoteResponse, error)
	GetQuote(context.Context, *GetQuoteRequest) (*GetQuoteResponse, error)
}

func RegisterServer(server *grpc.Server, implementation Server) {
	server.RegisterService(&grpc.ServiceDesc{
		ServiceName: "shopclass.pricing.v1.Pricing",
		HandlerType: (*Server)(nil),
		Methods:     []grpc.MethodDesc{{MethodName: "UseQuote", Handler: useQuoteHandler}, {MethodName: "GetQuote", Handler: getQuoteHandler}},
	}, implementation)
}

func getQuoteHandler(srv any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
	in := new(GetQuoteRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(Server).GetQuote(ctx, in)
	}
	info := &grpc.UnaryServerInfo{Server: srv, FullMethod: "/shopclass.pricing.v1.Pricing/GetQuote"}
	handler := func(ctx context.Context, req any) (any, error) {
		return srv.(Server).GetQuote(ctx, req.(*GetQuoteRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func useQuoteHandler(srv any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
	in := new(UseQuoteRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(Server).UseQuote(ctx, in)
	}
	info := &grpc.UnaryServerInfo{Server: srv, FullMethod: fullMethod}
	handler := func(ctx context.Context, req any) (any, error) {
		return srv.(Server).UseQuote(ctx, req.(*UseQuoteRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func UseQuote(ctx context.Context, conn *grpc.ClientConn, request *UseQuoteRequest, response *UseQuoteResponse) error {
	return conn.Invoke(ctx, fullMethod, request, response)
}

func GetQuote(ctx context.Context, conn *grpc.ClientConn, request *GetQuoteRequest, response *GetQuoteResponse) error {
	return conn.Invoke(ctx, "/shopclass.pricing.v1.Pricing/GetQuote", request, response)
}
