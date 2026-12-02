//go:build integration

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/shopclass/commerce/platform/testdb"
)

// wishlistRequest calls the handler the way the gateway does: the verified
// customer arrives in X-Customer-ID and the product ID as a path value.
func wishlistRequest(t *testing.T, a *cartApp, method, customerID, productID, body string) *httptest.ResponseRecorder {
	t.Helper()
	target := "/v1/wishlists"
	if productID != "" {
		target += "/" + productID
	}
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	if customerID != "" {
		request.Header.Set("X-Customer-ID", customerID)
	}
	request.SetPathValue("productId", productID)
	recorder := httptest.NewRecorder()
	switch {
	case method == http.MethodGet:
		a.getWishlist(recorder, request)
	case method == http.MethodPost:
		a.addWishlistItems(recorder, request)
	case method == http.MethodPut:
		a.addWishlistItem(recorder, request)
	case method == http.MethodDelete:
		a.removeWishlistItem(recorder, request)
	}
	return recorder
}

func wishlistIDs(t *testing.T, a *cartApp, customerID string) []string {
	t.Helper()
	recorder := wishlistRequest(t, a, http.MethodGet, customerID, "", "")
	var body wishlistResponse
	if recorder.Code != http.StatusOK || json.Unmarshal(recorder.Body.Bytes(), &body) != nil {
		t.Fatalf("GET wishlist: %d %s", recorder.Code, recorder.Body.String())
	}
	return body.ProductIDs
}

// Saving is idempotent and per customer, the list is newest first, a bulk
// save (guest favorites merged at sign-in) skips duplicates, and removal
// sticks. Guests cannot keep a server-side list.
func TestWishlistLifecycle(t *testing.T) {
	a := &cartApp{db: testdb.New(t, migrations, "migrations")}

	for _, id := range []string{"tv", "phone", "tv"} {
		if got := wishlistRequest(t, a, http.MethodPut, "customer-a", id, ""); got.Code != http.StatusOK {
			t.Fatalf("PUT %s: %d %s", id, got.Code, got.Body.String())
		}
	}
	if got := wishlistIDs(t, a, "customer-a"); strings.Join(got, ",") != "phone,tv" {
		t.Fatalf("list = %v, want newest first [phone tv] with tv once", got)
	}
	if got := wishlistIDs(t, a, "customer-b"); len(got) != 0 {
		t.Fatalf("another customer sees %v", got)
	}

	if got := wishlistRequest(t, a, http.MethodPost, "customer-a", "", `{"productIds":["laptop","tv"," laptop "]}`); got.Code != http.StatusOK {
		t.Fatalf("POST: %d %s", got.Code, got.Body.String())
	}
	if got := wishlistIDs(t, a, "customer-a"); len(got) != 3 {
		t.Fatalf("after bulk save list = %v, want 3 distinct products", got)
	}

	if got := wishlistRequest(t, a, http.MethodDelete, "customer-a", "tv", ""); got.Code != http.StatusNoContent {
		t.Fatalf("DELETE: %d", got.Code)
	}
	if got := wishlistIDs(t, a, "customer-a"); strings.Contains(strings.Join(got, ","), "tv") {
		t.Fatalf("removed product still listed: %v", got)
	}

	for _, guest := range []string{"", "guest-123"} {
		if got := wishlistRequest(t, a, http.MethodPut, guest, "tv", ""); got.Code != http.StatusUnauthorized {
			t.Fatalf("guest %q PUT: %d, want 401", guest, got.Code)
		}
	}
}

// The 100-product limit holds when saves race: with 99 saved, 20 different
// products saved at once leave exactly 100, and the rest get 409.
func TestWishlistLimitHoldsUnderConcurrentSaves(t *testing.T) {
	a := &cartApp{db: testdb.New(t, migrations, "migrations")}
	ids := make([]string, maxWishlistItems-1)
	for i := range ids {
		ids[i] = fmt.Sprintf("p%03d", i)
	}
	body, _ := json.Marshal(wishlistItemsRequest{ProductIDs: ids})
	if got := wishlistRequest(t, a, http.MethodPost, "customer-c", "", string(body)); got.Code != http.StatusOK {
		t.Fatalf("seed 99: %d %s", got.Code, got.Body.String())
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	codes := map[int]int{}
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			code := wishlistRequest(t, a, http.MethodPut, "customer-c", fmt.Sprintf("race-%02d", i), "").Code
			mu.Lock()
			codes[code]++
			mu.Unlock()
		}(i)
	}
	wg.Wait()

	if codes[http.StatusOK] != 1 || codes[http.StatusConflict] != 19 {
		t.Fatalf("status counts = %v, want exactly one 200 and nineteen 409", codes)
	}
	if got := wishlistIDs(t, a, "customer-c"); len(got) != maxWishlistItems {
		t.Fatalf("list has %d products, want %d", len(got), maxWishlistItems)
	}
	// Saving a product already in a full list is not an error.
	if got := wishlistRequest(t, a, http.MethodPut, "customer-c", "p000", "").Code; got != http.StatusOK {
		t.Fatalf("re-saving an existing product in a full list: %d, want 200", got)
	}
}
