package main

import (
	"errors"
	"testing"
	"time"
)

func TestVATExtractionFromInclusivePrices(t *testing.T) {
	cases := []struct{ gross, rate, want int64 }{
		{1180, 1800, 180}, {1080, 800, 80}, {1000, 0, 0}, {999, 1800, 152}, {1, 1800, 0}, {0, 1800, 0},
	}
	for _, c := range cases {
		if got := vatOf(c.gross, c.rate); got != c.want {
			t.Errorf("vatOf(%d, %d) = %d, want %d", c.gross, c.rate, got, c.want)
		}
	}
	if VATRateBps("reduced") != 800 || VATRateBps("EXEMPT") != 0 || VATRateBps("") != 1800 {
		t.Fatal("tax category mapping is wrong")
	}
}

func TestApplyTotalsShippingPerSellerAndDiscountAllocation(t *testing.T) {
	lines := []quoteLine{
		{ProductID: "a", LineMinor: 2000, VATRateBps: 1800, MerchantID: "s1"},
		{ProductID: "b", LineMinor: 1000, VATRateBps: 800, MerchantID: "s2"},
	}
	got := applyTotals(lines, shippingRule{FeeMinor: 300, FreeThresholdMinor: 1500}, 600)
	if got.SubtotalMinor != 3000 || got.DiscountMinor != 600 {
		t.Fatalf("subtotal/discount = %d/%d", got.SubtotalMinor, got.DiscountMinor)
	}
	// s1 reaches the free-shipping threshold; s2 pays the fee.
	if got.ShippingMinor != 300 || len(got.Shipping) != 1 || got.Shipping[0].MerchantID != "s2" {
		t.Fatalf("shipping = %+v", got.Shipping)
	}
	if got.TotalMinor != 3000+300-600 {
		t.Fatalf("total = %d", got.TotalMinor)
	}
	if lines[0].DiscountMinor+lines[1].DiscountMinor != 600 || lines[0].DiscountMinor != 400 {
		t.Fatalf("discount allocation = %d/%d", lines[0].DiscountMinor, lines[1].DiscountMinor)
	}
	wantVAT := vatOf(1600, 1800) + vatOf(800, 800) + vatOf(300, 1800)
	if got.VATMinor != wantVAT {
		t.Fatalf("VAT = %d, want %d", got.VATMinor, wantVAT)
	}
}

func TestApplyTotalsWithoutShippingOrDiscountMatchesSubtotal(t *testing.T) {
	lines := []quoteLine{{LineMinor: 2500, VATRateBps: 1800, MerchantID: "s1"}}
	got := applyTotals(lines, shippingRule{}, 0)
	if got.TotalMinor != 2500 || got.ShippingMinor != 0 || len(got.Shipping) != 0 {
		t.Fatalf("totals = %+v", got)
	}
}

func TestCouponRules(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	limit := int64(2)
	percent := coupon{Code: "TEN", PercentBps: 1000, Active: true, MinSubtotalMinor: 1000}
	if d, err := percent.discountFor(5000, "EUR", now); err != nil || d != 500 {
		t.Fatalf("percent discount = %d, %v", d, err)
	}
	if _, err := percent.discountFor(900, "EUR", now); !errors.Is(err, errCouponNotApplicable) {
		t.Fatal("minimum subtotal not enforced")
	}
	fixed := coupon{Code: "FIVE", AmountMinor: 500, Currency: "EUR", Active: true}
	if d, _ := fixed.discountFor(300, "EUR", now); d != 300 {
		t.Fatalf("fixed discount must be capped at subtotal, got %d", d)
	}
	if _, err := fixed.discountFor(5000, "ALL", now); err == nil {
		t.Fatal("currency mismatch accepted")
	}
	for name, c := range map[string]coupon{
		"inactive":    {PercentBps: 1000},
		"not started": {PercentBps: 1000, Active: true, StartsAt: &future},
		"ended":       {PercentBps: 1000, Active: true, EndsAt: &past},
		"used up":     {PercentBps: 1000, Active: true, MaxRedemptions: &limit, Redemptions: 2},
	} {
		if _, err := c.discountFor(5000, "EUR", now); err == nil {
			t.Errorf("%s coupon accepted", name)
		}
	}
	if code, ok := normalizedCouponCode(" summer-26 "); !ok || code != "SUMMER-26" {
		t.Fatalf("normalized code = %q %v", code, ok)
	}
	if _, ok := normalizedCouponCode("bad code!"); ok {
		t.Fatal("invalid coupon code accepted")
	}
}
