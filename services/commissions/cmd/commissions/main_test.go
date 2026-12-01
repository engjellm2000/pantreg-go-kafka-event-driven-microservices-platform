package main

import (
	"testing"

	"github.com/shopclass/commerce/contracts"
)

func TestGrossBySellerUsesOrderTotalWhenLinesAreMissing(t *testing.T) {
	got := grossBySeller(contracts.OrderPlacedData{Quantity: 3, TotalMinor: 10})
	if got["shopclass"] != 10 {
		t.Fatalf("legacy order gross = %d, want 10", got["shopclass"])
	}
}

func TestGrossBySellerSplitsLinesAndSkipsInvalidRows(t *testing.T) {
	got := grossBySeller(contracts.OrderPlacedData{
		TotalMinor: 999,
		Lines: []contracts.OrderLineData{
			{Quantity: 2, UnitPriceMinor: 150, MerchantID: "seller-a"},
			{Quantity: 1, UnitPriceMinor: 40, MerchantID: ""},
			{Quantity: 0, UnitPriceMinor: 500, MerchantID: "seller-a"},
		},
	})
	if got["seller-a"] != 300 || got["shopclass"] != 40 {
		t.Fatalf("gross by seller = %#v", got)
	}
	if _, ok := got["shopclass"]; !ok {
		t.Fatal("empty merchant id was not attributed to shopclass")
	}
}

func TestReversalAmount(t *testing.T) {
	tests := []struct {
		name                                  string
		payable, reversed, orderTotal, refund int64
		full                                  bool
		want                                  int64
	}{
		{"full refund reverses everything left", 900, 100, 1000, 500, true, 800},
		{"partial refund is proportional", 900, 0, 1000, 500, false, 450},
		{"partial capped at remaining", 900, 800, 1000, 500, false, 100},
		{"nothing left", 900, 900, 1000, 500, false, 0},
		{"unknown order total reverses remaining", 900, 0, 0, 10, false, 900},
	}
	for _, test := range tests {
		if got := reversalAmount(test.payable, test.reversed, test.orderTotal, test.refund, test.full); got != test.want {
			t.Errorf("%s: reversalAmount = %d, want %d", test.name, got, test.want)
		}
	}
}

func TestSplitKeepsEveryMinorUnit(t *testing.T) {
	for _, gross := range []int64{0, 1, 9, 10, 999, 123457} {
		commission, payable := split(gross)
		if commission+payable != gross || commission < 0 || payable < 0 {
			t.Fatalf("split(%d) = %d + %d", gross, commission, payable)
		}
	}
}
