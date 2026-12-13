package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A shop that has not accepted the seller terms cannot send listings to
// review; the check comes before the listing is touched.
func TestSubmitRequiresTerms(t *testing.T) {
	sellers := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Gateway-Auth") != "secret" || r.Header.Get("X-User-ID") != "owner-1" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"sellerId":"s1","sellerName":"Dyqani","termsAccepted":false}`))
	}))
	defer sellers.Close()
	t.Setenv("SELLERS_URL", sellers.URL)
	t.Setenv("AUTH_GATEWAY_SECRET", "secret")
	request := httptest.NewRequest(http.MethodPost, "/v1/seller/products/p1/submit", nil)
	request.SetPathValue("id", "p1")
	request.Header.Set("X-Customer-ID", "owner-1")
	recorder := httptest.NewRecorder()
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				t.Fatalf("submitListing went on to the database without checking the seller terms: %v", recovered)
			}
		}()
		(&catalog{}).submitListing(recorder, request)
	}()
	if recorder.Code != http.StatusConflict || !strings.Contains(recorder.Body.String(), "accept the seller terms before submitting listings") {
		t.Fatalf("status %d %s", recorder.Code, recorder.Body)
	}
}
