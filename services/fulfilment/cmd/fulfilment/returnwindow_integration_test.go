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
	"github.com/shopclass/commerce/platform/ordertracking"
	"github.com/shopclass/commerce/platform/testdb"
)

// Returns close 14 days after the order's last delivered shipment, for
// signed-in customers and guest links alike; delivering records the time
// and the order shows the deadline.
func TestReturnWindow(t *testing.T) {
	ctx := context.Background()
	t.Setenv("ORDER_TRACKING_SECRET", returnLinkSecret)
	s := &service{db: testdb.New(t, migrations, "migrations")}

	signedIn := func(orderID, customerID string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPost, "/v1/returns", strings.NewReader(`{"orderId":"`+orderID+`","reason":"OTHER"}`))
		request.Header.Set("X-Customer-ID", customerID)
		recorder := httptest.NewRecorder()
		s.createReturn(recorder, request)
		return recorder
	}
	deliveredAgo := func(orderID string, ago time.Duration) {
		t.Helper()
		if _, err := s.db.Exec(ctx, `UPDATE shipments SET status='DELIVERED',delivered_at=now()-make_interval(secs => $2) WHERE order_id=$1`,
			orderID, ago.Seconds()); err != nil {
			t.Fatal(err)
		}
	}

	// Delivered 15 days ago: closed, for the account path and the guest link.
	placeShipments(t, s, "late-order", "customer-1")
	deliveredAgo("late-order", 15*24*time.Hour)
	if recorder := signedIn("late-order", "customer-1"); recorder.Code != 409 || !strings.Contains(recorder.Body.String(), returnWindowClosed) {
		t.Fatalf("late signed-in return: %d %s", recorder.Code, recorder.Body.String())
	}
	placeShipments(t, s, "late-guest", "guest-late")
	deliveredAgo("late-guest", 15*24*time.Hour)
	lateLink := ordertracking.SignDocuments(returnLinkSecret, "late-guest", time.Now().Add(time.Hour))
	if recorder := returnLink(s, http.MethodPost, lateLink, `{"reason":"OTHER"}`); recorder.Code != 409 ||
		!strings.Contains(recorder.Body.String(), returnWindowClosed) {
		t.Fatalf("late guest return: %d %s", recorder.Code, recorder.Body.String())
	}
	var view linkedReturnView
	recorder := returnLink(s, http.MethodGet, lateLink, "")
	if err := json.Unmarshal(recorder.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	returnBy, err := time.Parse(time.RFC3339, view.ReturnBy)
	if err != nil || !view.Delivered || time.Until(returnBy) > -23*time.Hour || time.Until(returnBy) < -25*time.Hour {
		t.Fatalf("late guest view: %+v (%v)", view, err)
	}

	// 13 days: still open.
	placeShipments(t, s, "recent-order", "customer-1")
	deliveredAgo("recent-order", 13*24*time.Hour)
	if recorder := signedIn("recent-order", "customer-1"); recorder.Code != 201 {
		t.Fatalf("return on day 13: %d %s", recorder.Code, recorder.Body.String())
	}

	// Two sellers: the window counts from the last parcel, delivered through
	// the normal status updates, which record the time.
	if err := s.create(ctx, contracts.Event[contracts.OrderPlacedData]{ID: "placed-split", Type: contracts.OrderPlaced,
		Data: contracts.OrderPlacedData{OrderID: "split-order", CustomerID: "customer-2",
			Contact:  contracts.ContactData{Name: "Ardit", Phone: "+383"},
			Delivery: contracts.DeliveryAddressData{Address: "Rruga 1", City: "Prishtine"},
			Lines: []contracts.OrderLineData{
				{ProductID: "a", Quantity: 1, MerchantID: "s1", MerchantName: "One"},
				{ProductID: "b", Quantity: 1, MerchantID: "s2", MerchantName: "Two"},
			}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.markReady(ctx, "ready-split", "corr", "split-order"); err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	rows, err := s.db.Query(ctx, `SELECT seller_id,id FROM shipments WHERE order_id='split-order'`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var seller, id string
		if err := rows.Scan(&seller, &id); err != nil {
			t.Fatal(err)
		}
		ids[seller] = id
	}
	rows.Close()
	for _, seller := range []string{"s1", "s2"} {
		for _, status := range []string{"DISPATCHED", "DELIVERED"} {
			if code := patchShipment(s, ids[seller], status, "ADMIN"); code != http.StatusOK {
				t.Fatalf("%s %s: %d", seller, status, code)
			}
		}
	}
	var recorded int
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM shipments WHERE order_id='split-order' AND delivered_at > now() - interval '1 minute'`).
		Scan(&recorded); err != nil || recorded != 2 {
		t.Fatalf("delivery times recorded = %d (%v), want 2", recorded, err)
	}
	// The first parcel arrived 20 days ago, the second 2 days ago: still open.
	if _, err := s.db.Exec(ctx, `UPDATE shipments SET delivered_at=now()-interval '20 days' WHERE id=$1`, ids["s1"]); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(ctx, `UPDATE shipments SET delivered_at=now()-interval '2 days' WHERE id=$1`, ids["s2"]); err != nil {
		t.Fatal(err)
	}
	get := httptest.NewRequest(http.MethodGet, "/v1/fulfilments/split-order", nil)
	get.SetPathValue("orderId", "split-order")
	get.Header.Set("X-Customer-ID", "customer-2")
	got := httptest.NewRecorder()
	s.get(got, get)
	var summary shipment
	if err := json.Unmarshal(got.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	deadline, err := time.Parse(time.RFC3339, summary.ReturnBy)
	if err != nil || time.Until(deadline) < 11*24*time.Hour || time.Until(deadline) > 12*24*time.Hour {
		t.Fatalf("split order returnBy = %q (%v), want 12 days after the last parcel", summary.ReturnBy, err)
	}
	if recorder := signedIn("split-order", "customer-2"); recorder.Code != 201 {
		t.Fatalf("return 2 days after the last parcel: %d %s", recorder.Code, recorder.Body.String())
	}
}
