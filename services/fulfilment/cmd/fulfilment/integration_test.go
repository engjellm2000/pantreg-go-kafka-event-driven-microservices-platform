//go:build integration

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/testdb"
)

func patchShipment(s *service, shipmentID, status, role string) int {
	request := httptest.NewRequest(http.MethodPatch, "/v1/admin/shipments/"+shipmentID+"/status",
		strings.NewReader(`{"status":"`+status+`","courier":"Postex","trackingNumber":"TRK-1"}`))
	request.SetPathValue("id", shipmentID)
	request.Header.Set("X-Principal-Role", role)
	recorder := httptest.NewRecorder()
	s.adminUpdateShipment(recorder, request)
	return recorder.Code
}

func countOutbox(t *testing.T, s *service, eventType string) int {
	t.Helper()
	var count int
	if err := s.db.QueryRow(context.Background(), `SELECT count(*) FROM outbox WHERE payload->>'type'=$1`, eventType).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestShipmentsPerSellerAndDeliveryCompletesOnce(t *testing.T) {
	ctx := context.Background()
	s := &service{db: testdb.New(t, migrations, "migrations")}
	placed := contracts.Event[contracts.OrderPlacedData]{ID: "placed-1", Type: contracts.OrderPlaced, Data: contracts.OrderPlacedData{
		OrderID: "o1", CustomerID: "c1",
		Contact:  contracts.ContactData{Name: "Ardit", Phone: "+383"},
		Delivery: contracts.DeliveryAddressData{Address: "Rruga 1", City: "Prishtine"},
		Lines: []contracts.OrderLineData{
			{ProductID: "a", Quantity: 1, MerchantID: "s1", MerchantName: "One"},
			{ProductID: "b", Quantity: 2, MerchantID: "s2", MerchantName: "Two"},
			{ProductID: "c", Quantity: 1, MerchantID: "s1", MerchantName: "One"},
		},
	}}
	for i := 0; i < 2; i++ {
		if err := s.create(ctx, placed); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := s.db.Query(ctx, `SELECT id,seller_id,jsonb_array_length(lines),status FROM shipments WHERE order_id='o1' ORDER BY seller_id`)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for rows.Next() {
		var id, seller, status string
		var lines int
		if err := rows.Scan(&id, &seller, &lines, &status); err != nil {
			t.Fatal(err)
		}
		ids[seller] = id
		if status != "AWAITING_PAYMENT" || (seller == "s1" && lines != 2) || (seller == "s2" && lines != 1) {
			t.Fatalf("shipment %s: lines=%d status=%s", seller, lines, status)
		}
	}
	rows.Close()
	if len(ids) != 2 {
		t.Fatalf("shipments = %v; want one per seller", ids)
	}

	if code := patchShipment(s, ids["s1"], "DISPATCHED", "ADMIN"); code != http.StatusConflict {
		t.Fatalf("dispatch before payment status = %d; want 409", code)
	}
	if err := s.markReady(ctx, "confirmed-1", "corr", "o1"); err != nil {
		t.Fatal(err)
	}
	if code := patchShipment(s, ids["s1"], "DISPATCHED", "CUSTOMER"); code != http.StatusForbidden {
		t.Fatalf("customer update status = %d; want 403", code)
	}
	for _, seller := range []string{"s1", "s2"} {
		if code := patchShipment(s, ids[seller], "DISPATCHED", "WAREHOUSE_AGENT"); code != http.StatusOK {
			t.Fatalf("dispatch %s status = %d", seller, code)
		}
	}
	if code := patchShipment(s, ids["s1"], "DELIVERED", "ADMIN"); code != http.StatusOK {
		t.Fatalf("deliver s1 status = %d", code)
	}
	if n := countOutbox(t, s, contracts.OrderDelivered); n != 0 {
		t.Fatalf("OrderDelivered emitted with a shipment still in transit (%d)", n)
	}
	if code := patchShipment(s, ids["s2"], "DELIVERED", "ADMIN"); code != http.StatusOK {
		t.Fatalf("deliver s2 status = %d", code)
	}
	if code := patchShipment(s, ids["s2"], "DELIVERED", "ADMIN"); code != http.StatusOK { // idempotent repeat
		t.Fatalf("repeat delivery status = %d", code)
	}
	if n := countOutbox(t, s, contracts.OrderDelivered); n != 1 {
		t.Fatalf("OrderDelivered events = %d; want exactly 1", n)
	}
	var tracking string
	_ = s.db.QueryRow(ctx, `SELECT tracking_number FROM shipments WHERE id=$1`, ids["s1"]).Scan(&tracking)
	if tracking != "TRK-1" {
		t.Fatalf("tracking number = %q", tracking)
	}
}

func TestCancellationClosesOnlyUndispatchedShipments(t *testing.T) {
	ctx := context.Background()
	s := &service{db: testdb.New(t, migrations, "migrations")}
	placed := contracts.Event[contracts.OrderPlacedData]{ID: "placed-2", Type: contracts.OrderPlaced, Data: contracts.OrderPlacedData{
		OrderID: "o2", CustomerID: "c1", Lines: []contracts.OrderLineData{{ProductID: "a", Quantity: 1, MerchantID: "s1"}}}}
	if err := s.create(ctx, placed); err != nil {
		t.Fatal(err)
	}
	if err := s.closeShipments(ctx, "failed-2", "corr", "o2"); err != nil {
		t.Fatal(err)
	}
	var status string
	_ = s.db.QueryRow(ctx, `SELECT status FROM shipments WHERE order_id='o2'`).Scan(&status)
	if status != "CANCELLED" {
		t.Fatalf("status = %s; want CANCELLED", status)
	}
}
