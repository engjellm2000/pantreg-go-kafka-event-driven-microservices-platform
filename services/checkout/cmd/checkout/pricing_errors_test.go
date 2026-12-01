package main

import (
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// A pricing timeout or outage must surface as 503 (retryable), never as the
// 409/422 that tells the client its quote is unusable. Under a 200-checkout
// burst, UseQuote deadline errors were being reported as 409.
func TestPricingUnavailableSeparatesOutagesFromRejections(t *testing.T) {
	for _, test := range []struct {
		name string
		err  error
		want bool
	}{
		{"success", nil, false},
		{"deadline", status.Error(codes.DeadlineExceeded, "context deadline exceeded"), true},
		{"unavailable", status.Error(codes.Unavailable, "pricing database unavailable"), true},
		{"overloaded", status.Error(codes.ResourceExhausted, "too many requests"), true},
		{"quote used", status.Error(codes.FailedPrecondition, "quote is not active"), false},
		{"quote missing", status.Error(codes.NotFound, "quote not found"), false},
		{"plain error", errors.New("boom"), false},
	} {
		if got := pricingUnavailable(test.err); got != test.want {
			t.Errorf("%s: pricingUnavailable = %v, want %v", test.name, got, test.want)
		}
	}
}
