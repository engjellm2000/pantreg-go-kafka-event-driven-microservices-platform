package main

import (
	"context"
	"testing"
	"time"
)

func TestPricingCallContextHasDeadline(t *testing.T) {
	ctx, cancel := pricingCallContext(context.Background())
	defer cancel()

	deadline, ok := ctx.Deadline()
	remaining := time.Until(deadline)
	if !ok || remaining <= 0 || remaining > pricingRPCTimeout {
		t.Fatalf("pricing RPC deadline remaining = %s, has deadline = %v", remaining, ok)
	}
}

func TestInstallmentsRejectedUnlessEnabled(t *testing.T) {
	t.Setenv("CHECKOUT_INSTALLMENTS_ENABLED", "")
	for _, method := range []string{"INSTALLMENT_NLB", "INSTALLMENT_RAIFFEISEN", "INSTALLMENT_TEB", "INSTALLMENT_PROCREDIT"} {
		if got := normalizedPaymentMethod(method); got != "" {
			t.Fatalf("normalizedPaymentMethod(%q) = %q with installments disabled; want rejection", method, got)
		}
	}
}

func TestNormalizedPaymentMethod(t *testing.T) {
	t.Setenv("CHECKOUT_INSTALLMENTS_ENABLED", "true")
	tests := map[string]string{
		"":                       "COD",
		"cod":                    "COD",
		"Raiffeisen":             "RAIFFEISEN",
		"INSTALLMENT_NLB":        "INSTALLMENT_NLB",
		"INSTALLMENT_RAIFFEISEN": "INSTALLMENT_RAIFFEISEN",
		"INSTALLMENT_TEB":        "INSTALLMENT_TEB",
		"INSTALLMENT_PROCREDIT":  "INSTALLMENT_PROCREDIT",
		"bitcoin":                "",
	}
	for input, want := range tests {
		if got := normalizedPaymentMethod(input); got != want {
			t.Errorf("normalizedPaymentMethod(%q) = %q; want %q", input, got, want)
		}
	}
}

func TestQuoteRefusalPassesOnlyCouponReasons(t *testing.T) {
	for message, want := range map[string]string{
		"you have already used this coupon":                  "you have already used this coupon",
		"coupon is no longer available; request a new quote": "coupon is no longer available; request a new quote",
		"quote is not active":                                "quote could not be consumed",
		"pricing database unavailable":                       "quote could not be consumed",
		"":                                                   "quote could not be consumed",
	} {
		if got := quoteRefusal(message); got != want {
			t.Errorf("quoteRefusal(%q) = %q, want %q", message, got, want)
		}
	}
}
