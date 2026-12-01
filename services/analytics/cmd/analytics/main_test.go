package main

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/shopclass/commerce/contracts"
)

func TestPurchaseLinesAggregatesValidProductLines(t *testing.T) {
	got := purchaseLines([]contracts.OrderLineData{
		{ProductID: " item-2 ", MerchantID: "seller-b", Quantity: 1},
		{ProductID: "item-1", MerchantID: "seller-a", Quantity: 2},
		{ProductID: "item-1", MerchantID: "seller-a", Quantity: 3},
		{ProductID: "item-3", MerchantID: "seller-c", Quantity: 0},
		{ProductID: "item-4", Quantity: 1},
	})
	want := []purchaseLine{
		{ProductID: "item-1", MerchantID: "seller-a", Quantity: 5},
		{ProductID: "item-2", MerchantID: "seller-b", Quantity: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("purchaseLines() = %#v, want %#v", got, want)
	}
}

func TestPopularProductsRejectsInvalidRequest(t *testing.T) {
	tests := []struct {
		name  string
		query string
	}{
		{name: "missing merchant"},
		{name: "missing merchant with limit", query: "?limit=4"},
		{name: "empty merchant list", query: "?merchantIds=merchant-a,,"},
		{name: "too many merchants", query: "?merchantIds=" + strings.Repeat("merchant-a,", 100) + "merchant-a"},
		{name: "both merchant forms", query: "?merchantId=merchant-a&merchantIds=merchant-b"},
		{name: "invalid limit", query: "?merchantId=seller-1&limit=0"},
		{name: "oversized limit", query: "?merchantId=seller-1&limit=21"},
		{name: "non-numeric limit", query: "?merchantId=seller-1&limit=many"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/v1/analytics/popular-products"+test.query, nil)
			response := httptest.NewRecorder()
			(&app{}).popularProducts(response, request)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
			}
		})
	}
}
