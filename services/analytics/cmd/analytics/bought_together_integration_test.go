//go:build integration

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/testdb"
)

func TestBoughtTogetherNeedsTwoPaidOrders(t *testing.T) {
	ctx := context.Background()
	a := &app{db: testdb.New(t, migrations, "migrations")}
	send := func(id, eventType, orderID string, data any) {
		t.Helper()
		raw, _ := json.Marshal(map[string]any{"id": id, "type": eventType, "occurredAt": time.Now().UTC(), "key": orderID, "data": data})
		var event envelope
		_ = json.Unmarshal(raw, &event)
		if err := a.recordEvent(ctx, "commerce.orders.v1", raw, event); err != nil {
			t.Fatal(err)
		}
	}
	place := func(orderID string, products ...string) {
		lines := []contracts.OrderLineData{}
		for _, product := range products {
			lines = append(lines, contracts.OrderLineData{ProductID: product, MerchantID: "m", Quantity: 1, UnitPriceMinor: 1000})
		}
		send("placed-"+orderID, contracts.OrderPlaced, orderID, contracts.OrderPlacedData{OrderID: orderID, Lines: lines})
	}
	paid := func(eventID, orderID string) {
		send(eventID, contracts.OrderPaid, orderID, contracts.OrderPaidData{OrderID: orderID})
	}
	place("o1", "watch", "strap", "charger")
	paid("paid-o1", "o1")
	paid("paid-o1-again", "o1") // a redelivered payment event is not counted twice
	place("o2", "watch", "strap")
	paid("paid-o2", "o2")
	place("o3", "watch", "charger") // never paid
	place("o4", "watch", "case")
	paid("paid-o4", "o4")

	query := func(target string) (int, []string) {
		recorder := httptest.NewRecorder()
		a.boughtTogether(recorder, httptest.NewRequest(http.MethodGet, target, nil))
		var body struct{ Items []boughtTogether }
		_ = json.Unmarshal(recorder.Body.Bytes(), &body)
		ids := []string{}
		for _, item := range body.Items {
			ids = append(ids, item.ProductID)
		}
		return recorder.Code, ids
	}
	if code, ids := query("/v1/analytics/bought-together?productIds=watch"); code != 200 || !slices.Equal(ids, []string{"strap"}) {
		t.Fatalf("watch: %d %v, want [strap] (charger and case are in one paid order each)", code, ids)
	}
	if _, ids := query("/v1/analytics/bought-together?productIds=strap"); !slices.Equal(ids, []string{"watch"}) {
		t.Fatalf("strap: %v, want [watch]", ids)
	}
	if _, ids := query("/v1/analytics/bought-together?productIds=watch,strap"); len(ids) != 0 {
		t.Fatalf("a cart with both: %v, want nothing (never recommend what is in it)", ids)
	}
	if code, _ := query("/v1/analytics/bought-together"); code != http.StatusBadRequest {
		t.Fatalf("no productIds: %d, want 400", code)
	}
	var orders int64
	if err := a.db.QueryRow(ctx, `SELECT orders FROM analytics_co_purchases WHERE product_id='watch' AND other_id='strap'`).Scan(&orders); err != nil || orders != 2 {
		t.Fatalf("watch+strap counted %d, %v; want 2", orders, err)
	}
}
