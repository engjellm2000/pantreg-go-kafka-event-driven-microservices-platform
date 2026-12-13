package main

import (
	"encoding/json"
	"os"
	"testing"
)

// The storefront's seller terms state the commission; the commission
// service must charge exactly that.
func TestSellerTermsMatchStorefront(t *testing.T) {
	raw, err := os.ReadFile("../../../../web/app/business.json")
	if err != nil {
		t.Fatal(err)
	}
	var business struct {
		SellerTerms struct {
			CommissionPercent int64 `json:"commissionPercent"`
		} `json:"sellerTerms"`
	}
	if err := json.Unmarshal(raw, &business); err != nil {
		t.Fatal(err)
	}
	if business.SellerTerms.CommissionPercent != commissionPercent {
		t.Fatalf("business.json commissionPercent = %d, commissions charges %d", business.SellerTerms.CommissionPercent, commissionPercent)
	}
	if commission, _ := split(10000); commission != 100*commissionPercent {
		t.Fatalf("split(10000) commission = %d", commission)
	}
}
