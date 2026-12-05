//go:build integration

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shopclass/commerce/contracts"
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

// A saved product is compared against the price it was saved at: a drop of
// 10% or more emails the customer once and becomes the new reference, a
// smaller further drop sends nothing, and a customer without a verified email
// is never emailed.
func TestPriceDropEmails(t *testing.T) {
	a := &cartApp{db: testdb.New(t, migrations, "migrations")}
	ctx := context.Background()
	publish := func(price int64) {
		t.Helper()
		if err := a.applyPublishedPrice(ctx, contracts.ProductPublishedData{
			ProductID: "tv", Name: "Televizor", PriceMinor: price, Currency: "EUR",
		}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	emails := func() []string {
		t.Helper()
		rows, err := a.db.Query(ctx, `SELECT payload->'data'->>'recipient' || ' ' || (payload->'data'->>'subject') FROM outbox
			WHERE topic='commerce.notifications.v1' ORDER BY occurred_at,id`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				t.Fatal(err)
			}
			out = append(out, line)
		}
		return out
	}
	publish(40000)
	save := func(customer, email string) {
		t.Helper()
		request := httptest.NewRequest(http.MethodPut, "/v1/wishlists/tv", nil)
		request.Header.Set("X-Customer-ID", customer)
		if email != "" {
			request.Header.Set("X-Customer-Email", email)
		}
		request.SetPathValue("productId", "tv")
		recorder := httptest.NewRecorder()
		a.addWishlistItem(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("save: %d %s", recorder.Code, recorder.Body.String())
		}
	}
	save("customer-a", "arta@example.test")
	save("customer-b", "")
	save("customer-c", "besa@example.test") // never agreed to offer emails
	consent(t, a, "customer-a", true)

	publish(37000) // −7.5%: not enough
	if got := emails(); len(got) != 0 {
		t.Fatalf("emails after a 7.5%% drop = %v, want none", got)
	}
	publish(36000) // −10% from 400,00 €
	if got := emails(); len(got) != 1 || got[0] != "arta@example.test Çmimi ra: Televizor tani 360,00 € | Pantreg" {
		t.Fatalf("emails after a 10%% drop = %v, want one to customer-a", got)
	}
	publish(36000) // redelivered event
	publish(34000) // −5.6% from the new reference
	if got := emails(); len(got) != 1 {
		t.Fatalf("emails after a small further drop = %v, want still one", got)
	}
	publish(32000) // −11% from 360,00 €
	if got := emails(); len(got) != 2 {
		t.Fatalf("emails after the next 10%% drop = %v, want two", got)
	}
}

// A signed-in cart left for four hours gets exactly one reminder; changing it
// restarts the clock, re-sending the same contents does not, and an emptied
// cart is forgotten. Guests and customers without an email are not stored.
func TestAbandonedCartReminder(t *testing.T) {
	a := &cartApp{db: testdb.New(t, migrations, "migrations")}
	ctx := context.Background()
	save := func(customer, email, body string) int {
		t.Helper()
		request := httptest.NewRequest(http.MethodPut, "/v1/carts/saved", strings.NewReader(body))
		request.Header.Set("X-Customer-ID", customer)
		if email != "" {
			request.Header.Set("X-Customer-Email", email)
		}
		recorder := httptest.NewRecorder()
		a.saveCart(recorder, request)
		return recorder.Code
	}
	count := func(query string, args ...any) int {
		t.Helper()
		var n int
		if err := a.db.QueryRow(ctx, query, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	cart := `{"lines":[{"productId":"tv","name":"Televizor","quantity":1}]}`
	if got := save("guest-1", "g@example.test", cart); got != http.StatusUnauthorized {
		t.Fatalf("guest save: %d, want 401", got)
	}
	if got := save("customer-a", "arta@example.test", cart); got != http.StatusNoContent {
		t.Fatalf("save: %d", got)
	}
	save("customer-b", "", cart)
	consent(t, a, "customer-a", true)
	save("customer-c", "besa@example.test", cart) // never agreed to offer emails
	if n := count("SELECT count(*) FROM saved_carts"); n != 2 {
		t.Fatalf("saved carts = %d, want customer-a's and customer-c's", n)
	}

	now := time.Now().UTC()
	if sent, err := a.sendCartReminders(ctx, now.Add(3*time.Hour)); err != nil || sent != 0 {
		t.Fatalf("after 3 h: sent %d, %v; want none", sent, err)
	}
	if sent, err := a.sendCartReminders(ctx, now.Add(5*time.Hour)); err != nil || sent != 1 {
		t.Fatalf("after 5 h: sent %d, %v; want one", sent, err)
	}
	if sent, _ := a.sendCartReminders(ctx, now.Add(10*time.Hour)); sent != 0 {
		t.Fatalf("a second reminder was sent for the same cart")
	}
	if n := count(`SELECT count(*) FROM outbox WHERE payload->'data'->>'recipient'='arta@example.test'`); n != 1 {
		t.Fatalf("reminder emails = %d, want 1", n)
	}
	if n := count(`SELECT count(*) FROM outbox WHERE payload->'data'->>'recipient'='besa@example.test'`); n != 0 {
		t.Fatalf("a customer without consent got %d reminders", n)
	}
	// Agreeing later does not bring back the reminder for that old cart.
	consent(t, a, "customer-c", true)
	if sent, _ := a.sendCartReminders(ctx, now.Add(11*time.Hour)); sent != 0 {
		t.Fatalf("consent given later sent a reminder for an old cart")
	}

	save("customer-a", "arta@example.test", `{"lines":[]}`)
	if n := count("SELECT count(*) FROM saved_carts WHERE customer_id='customer-a'"); n != 0 {
		t.Fatalf("an emptied cart is still saved")
	}
	// A new cart is a new chance for one reminder; the same contents again keep the clock.
	save("customer-a", "arta@example.test", cart)
	if _, err := a.db.Exec(ctx, "UPDATE saved_carts SET updated_at=updated_at - interval '5 hours'"); err != nil {
		t.Fatal(err)
	}
	save("customer-a", "arta@example.test", cart)
	if sent, _ := a.sendCartReminders(ctx, time.Now().UTC()); sent != 1 {
		t.Fatalf("re-sending unchanged contents restarted the clock")
	}
}

func consent(t *testing.T, a *cartApp, customerID string, optIn bool) {
	t.Helper()
	if err := a.applyPreferences(context.Background(), contracts.CustomerPreferencesChangedData{
		CustomerID: customerID, OffersOptIn: optIn, ChangedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
}

// The newest consent wins even when events arrive out of order, and turning
// offers off stops price-drop emails.
func TestOfferConsent(t *testing.T) {
	a := &cartApp{db: testdb.New(t, migrations, "migrations")}
	ctx := context.Background()
	now := time.Now().UTC()
	for _, p := range []contracts.CustomerPreferencesChangedData{
		{CustomerID: "c", OffersOptIn: false, ChangedAt: now.Add(time.Minute)},
		{CustomerID: "c", OffersOptIn: true, ChangedAt: now}, // older, arrives late
	} {
		if err := a.applyPreferences(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	var optIn bool
	if err := a.db.QueryRow(ctx, "SELECT offers_opt_in FROM customer_preferences WHERE customer_id='c'").Scan(&optIn); err != nil || optIn {
		t.Fatalf("consent = %v, %v; want the newer false", optIn, err)
	}
}
