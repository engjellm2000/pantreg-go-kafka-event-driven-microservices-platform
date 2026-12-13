package main

import (
	"encoding/json"
	"os"
	"testing"
)

// The storefront's seller terms state the payout hold; settlements must
// hold earnings exactly that long.
func TestSellerTermsMatchStorefront(t *testing.T) {
	raw, err := os.ReadFile("../../../../web/app/business.json")
	if err != nil {
		t.Fatal(err)
	}
	var business struct {
		SellerTerms struct {
			PayoutHoldDays int `json:"payoutHoldDays"`
		} `json:"sellerTerms"`
	}
	if err := json.Unmarshal(raw, &business); err != nil {
		t.Fatal(err)
	}
	if business.SellerTerms.PayoutHoldDays != defaultHoldDays {
		t.Fatalf("business.json payoutHoldDays = %d, settlements defaultHoldDays = %d", business.SellerTerms.PayoutHoldDays, defaultHoldDays)
	}
	t.Setenv("SETTLEMENT_HOLD_DAYS", "")
	if got := holdPeriod().Hours() / 24; int(got) != defaultHoldDays {
		t.Fatalf("holdPeriod() = %v days", got)
	}
}
