package main

import (
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestUseQuoteErrorCodes(t *testing.T) {
	for message, want := range map[string]codes.Code{
		"pricing database unavailable":                       codes.Unavailable,
		"quote could not be consumed":                        codes.Unavailable,
		"quote not found":                                    codes.NotFound,
		"quote is not active":                                codes.FailedPrecondition,
		"coupon is no longer available; request a new quote": codes.FailedPrecondition,
	} {
		if got := status.Code(useQuoteError(message)); got != want {
			t.Errorf("%q: code %v, want %v", message, got, want)
		}
	}
}
