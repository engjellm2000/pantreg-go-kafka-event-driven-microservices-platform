package main

import "testing"

func TestPriceWriteAuthorization(t *testing.T) {
	for role, want := range map[string]bool{"ADMIN": true, "SUPER_ADMIN": true, "CUSTOMER": false, "SELLER_OWNER": false, "": false} {
		if got := priceWriteAllowed(role); got != want {
			t.Fatalf("priceWriteAllowed(%q) = %v, want %v", role, got, want)
		}
	}
}

func TestQuoteIDForRequestIsStableAndCustomerScoped(t *testing.T) {
	first := quoteIDForRequest("customer-a", "checkout-key")
	if first == "" || first != quoteIDForRequest("customer-a", "checkout-key") {
		t.Fatal("quote ID is not stable for the same customer and key")
	}
	if first == quoteIDForRequest("customer-b", "checkout-key") {
		t.Fatal("quote ID should differ across customer principals")
	}
	if first == quoteIDForRequest("customer-a", "different-key") {
		t.Fatal("quote ID should differ across checkout intents")
	}
}

func TestQuoteIntentMatches(t *testing.T) {
	existing := quote{
		CartID:     "cart-1",
		CustomerID: "customer-1",
		Currency:   "EUR",
		Lines: []quoteLine{
			{ProductID: "product-1", Quantity: 2},
			{ProductID: "product-2", Quantity: 1},
		},
	}
	request := quoteRequest{
		CartID:     "cart-1",
		CustomerID: "customer-1",
		Currency:   "EUR",
		Lines: []quoteRequestLine{
			{ProductID: "product-1", Quantity: 2},
			{ProductID: "product-2", Quantity: 1},
		},
	}

	if !quoteIntentMatches(existing, request) {
		t.Fatal("expected identical quote intent to match")
	}
	request.Lines[0].Quantity++
	if quoteIntentMatches(existing, request) {
		t.Fatal("expected changed quantities to use a different quote intent")
	}
}

func TestBuildQuoteLinesUsesBatchedPricesAndPreservesRequestedLines(t *testing.T) {
	requested := []quoteRequestLine{
		{ProductID: "product-1", Quantity: 2},
		{ProductID: "product-2", Quantity: 1},
		{ProductID: "product-1", Quantity: 1},
	}
	prices := map[string]priceRecord{
		"product-1": {UnitMinor: 125, MerchantID: "seller-1", MerchantName: "Seller", MerchantType: "PARTNER"},
		"product-2": {UnitMinor: 300, MerchantID: "shopclass", MerchantName: "ShopClass", MerchantType: "OWN"},
	}
	lines, total, err := buildQuoteLines(requested, prices)
	if err != nil {
		t.Fatal(err)
	}
	if total != 675 || len(lines) != 3 || lines[0].LineMinor != 250 || lines[2].ProductID != "product-1" {
		t.Fatalf("unexpected quote lines and total: lines=%+v total=%d", lines, total)
	}
}

func TestBuildQuoteLinesRejectsMissingPriceAndOverflow(t *testing.T) {
	if _, _, err := buildQuoteLines([]quoteRequestLine{{ProductID: "missing", Quantity: 1}}, map[string]priceRecord{}); err == nil {
		t.Fatal("expected missing product price to fail")
	}
	if _, _, err := buildQuoteLines([]quoteRequestLine{{ProductID: "large", Quantity: 2}}, map[string]priceRecord{
		"large": {UnitMinor: int64(^uint64(0) >> 1)},
	}); err == nil {
		t.Fatal("expected quote amount overflow to fail")
	}
}
