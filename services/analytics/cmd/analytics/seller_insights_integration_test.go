//go:build integration

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/testdb"
)

// A seller sees views, add-to-cart clicks, paid orders and gross sales of
// their own listings only; unknown products are not counted.
func TestSellerInsightsCountOwnListings(t *testing.T) {
	ctx := context.Background()
	a := &app{db: testdb.New(t, migrations, "migrations")}
	for _, p := range [][3]string{{"watch", "shop-a", "Ora"}, {"bag", "shop-a", "Çantë"}, {"rival", "shop-b", "Rival"}} {
		if err := upsertProduct(ctx, a.db, p[0], p[1], p[2]); err != nil {
			t.Fatal(err)
		}
	}
	interact := func(productID, kind string) int {
		recorder := httptest.NewRecorder()
		a.recordInteraction(recorder, httptest.NewRequest(http.MethodPost, "/v1/analytics/interactions",
			strings.NewReader(`{"productId":"`+productID+`","kind":"`+kind+`"}`)))
		return recorder.Code
	}
	for _, c := range [][2]string{{"watch", "view"}, {"watch", "view"}, {"watch", "cart"}, {"bag", "view"}, {"rival", "view"}, {"made-up", "view"}} {
		if code := interact(c[0], c[1]); code != http.StatusNoContent {
			t.Fatalf("interaction %v: %d", c, code)
		}
	}
	if code := interact("watch", "purchase"); code != http.StatusBadRequest {
		t.Fatalf("unknown kind: %d, want 400", code)
	}
	var unknown int
	if err := a.db.QueryRow(ctx, `SELECT count(*) FROM analytics_product_activity_daily WHERE product_id='made-up'`).Scan(&unknown); err != nil || unknown != 0 {
		t.Fatalf("made-up product counted: %d, %v", unknown, err)
	}

	// An order with two watches (one discounted) is placed and paid.
	now := time.Now().UTC()
	send := func(id, eventType string, data any) {
		t.Helper()
		raw, _ := json.Marshal(map[string]any{"id": id, "type": eventType, "occurredAt": now, "key": "order-1", "data": data})
		var event envelope
		_ = json.Unmarshal(raw, &event)
		if err := a.recordEvent(ctx, "commerce.orders.v1", raw, event); err != nil {
			t.Fatal(err)
		}
	}
	send("e1", contracts.OrderPlaced, contracts.OrderPlacedData{OrderID: "order-1", Lines: []contracts.OrderLineData{
		{ProductID: "watch", MerchantID: "shop-a", Name: "Ora", Quantity: 2, UnitPriceMinor: 26900, DiscountMinor: 500},
		{ProductID: "rival", MerchantID: "shop-b", Quantity: 1, UnitPriceMinor: 1000},
	}})
	send("e2", contracts.OrderPaid, contracts.OrderPaidData{OrderID: "order-1"})

	resolveSeller = func(*http.Request) (string, error) { return "shop-a", nil }
	recorder := httptest.NewRecorder()
	a.sellerInsights(recorder, httptest.NewRequest(http.MethodGet, "/v1/seller/analytics?days=7", nil))
	var body struct {
		Days     int
		Listings []listingInsight
		Daily    []dailyInsight
	}
	if recorder.Code != http.StatusOK || json.Unmarshal(recorder.Body.Bytes(), &body) != nil {
		t.Fatalf("insights: %d %s", recorder.Code, recorder.Body.String())
	}
	want := []listingInsight{
		{ProductID: "watch", Name: "Ora", Views: 2, CartAdds: 1, Orders: 1, Units: 2, RevenueMinor: 53300},
		{ProductID: "bag", Name: "Çantë", Views: 1},
	}
	if len(body.Listings) != len(want) {
		t.Fatalf("listings = %+v, want %+v", body.Listings, want)
	}
	for i := range want {
		if body.Listings[i] != want[i] {
			t.Fatalf("listing %d = %+v, want %+v", i, body.Listings[i], want[i])
		}
	}
	if len(body.Daily) != 7 || body.Daily[6].Views != 3 || body.Daily[6].Orders != 1 || body.Daily[6].RevenueMinor != 53300 || body.Daily[0].Views != 0 {
		t.Fatalf("daily = %+v, want 7 days with today's 3 views, 1 order and 533,00", body.Daily)
	}
	if recorder := httptest.NewRecorder(); func() int {
		a.sellerInsights(recorder, httptest.NewRequest(http.MethodGet, "/v1/seller/analytics?days=12", nil))
		return recorder.Code
	}() != http.StatusBadRequest {
		t.Fatal("days other than 7 or 30 should be refused")
	}
}
