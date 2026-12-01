package main

import (
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestNormalizeWishlistProductIDs(t *testing.T) {
	got, ok := normalizeWishlistProductIDs([]string{" product-1 ", "product-1", "product-2"})
	if !ok {
		t.Fatal("expected valid product IDs")
	}
	if want := []string{"product-1", "product-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("normalized product IDs = %#v, want %#v", got, want)
	}

	for _, productIDs := range [][]string{{""}, {string(make([]byte, 161))}, make([]string, maxWishlistItems+1)} {
		if _, ok := normalizeWishlistProductIDs(productIDs); ok {
			t.Fatalf("expected invalid product IDs to be rejected: %#v", productIDs)
		}
	}
}

func TestWishlistCustomerIDRejectsGuestAndMissingIdentity(t *testing.T) {
	for _, customerID := range []string{"", "guest-abc123"} {
		request := httptest.NewRequest("GET", "/v1/wishlists", nil)
		request.Header.Set("X-Customer-ID", customerID)
		if _, ok := wishlistCustomerID(request); ok {
			t.Fatalf("wishlistCustomerID accepted %q", customerID)
		}
	}
	request := httptest.NewRequest("GET", "/v1/wishlists", nil)
	request.Header.Set("X-Customer-ID", "customer-123")
	if got, ok := wishlistCustomerID(request); !ok || got != "customer-123" {
		t.Fatalf("wishlistCustomerID = %q, %v; want customer-123, true", got, ok)
	}
}
