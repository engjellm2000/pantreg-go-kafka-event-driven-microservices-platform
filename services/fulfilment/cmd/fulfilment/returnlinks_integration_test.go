//go:build integration

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/ordertracking"
	"github.com/shopclass/commerce/platform/testdb"
)

const returnLinkSecret = "0123456789abcdef0123456789abcdef-test"

func placeShipments(t *testing.T, s *service, orderID, customerID string) {
	t.Helper()
	if err := s.create(context.Background(), contracts.Event[contracts.OrderPlacedData]{ID: "placed-" + orderID, Type: contracts.OrderPlaced,
		Data: contracts.OrderPlacedData{OrderID: orderID, CustomerID: customerID,
			Contact:  contracts.ContactData{Name: "Ardit", Phone: "+383"},
			Delivery: contracts.DeliveryAddressData{Address: "Rruga 1", City: "Prishtine"},
			Lines:    []contracts.OrderLineData{{ProductID: "a", Quantity: 1, MerchantID: "s1", MerchantName: "One"}},
		}}); err != nil {
		t.Fatal(err)
	}
}

func deliver(t *testing.T, s *service, orderID string) {
	t.Helper()
	if _, err := s.db.Exec(context.Background(), `UPDATE shipments SET status='DELIVERED',delivered_at=now() WHERE order_id=$1`, orderID); err != nil {
		t.Fatal(err)
	}
}

func returnLink(s *service, method, token, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, "/v1/return-links?t="+url.QueryEscape(token), strings.NewReader(body))
	recorder := httptest.NewRecorder()
	if method == http.MethodPost {
		s.createLinkedReturn(recorder, request)
	} else {
		s.linkedReturn(recorder, request)
	}
	return recorder
}

// A documents link shows a guest's return status and requests a return for
// exactly its order once delivered, with the guest as the customer; plain,
// expired, foreign-secret and unknown-order links, and a missing secret, get
// 404. The signed-in path still works after sharing its logic.
func TestGuestReturnLinks(t *testing.T) {
	ctx := context.Background()
	t.Setenv("ORDER_TRACKING_SECRET", returnLinkSecret)
	s := &service{db: testdb.New(t, migrations, "migrations")}
	placeShipments(t, s, "guest-order", "guest-abc")
	placeShipments(t, s, "account-order", "customer-1")
	token := ordertracking.SignDocuments(returnLinkSecret, "guest-order", time.Now().Add(time.Hour))

	readView := func() linkedReturnView {
		t.Helper()
		recorder := returnLink(s, http.MethodGet, token, "")
		if recorder.Code != 200 || recorder.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("status view: %d %s", recorder.Code, recorder.Body.String())
		}
		if strings.Contains(recorder.Body.String(), "guest-abc") {
			t.Fatalf("status view exposes the customer: %s", recorder.Body.String())
		}
		var view linkedReturnView
		if err := json.Unmarshal(recorder.Body.Bytes(), &view); err != nil {
			t.Fatal(err)
		}
		return view
	}

	if view := readView(); view.Delivered || view.Request != nil {
		t.Fatalf("before delivery: %+v", view)
	}
	if recorder := returnLink(s, http.MethodPost, token, `{"reason":"DAMAGED"}`); recorder.Code != 409 {
		t.Fatalf("return before delivery: %d, want 409", recorder.Code)
	}

	deliver(t, s, "guest-order")
	deliver(t, s, "account-order")
	if view := readView(); !view.Delivered || view.Request != nil {
		t.Fatalf("after delivery: %+v", view)
	}
	if recorder := returnLink(s, http.MethodPost, token, `{"reason":"nonsense"}`); recorder.Code != 400 {
		t.Fatalf("unknown reason: %d, want 400", recorder.Code)
	}
	// The body cannot redirect the request to another order.
	recorder := returnLink(s, http.MethodPost, token, `{"orderId":"account-order","reason":"damaged","details":" Ekrani i thyer "}`)
	if recorder.Code != 201 || strings.Contains(recorder.Body.String(), "guest-abc") {
		t.Fatalf("guest return: %d %s", recorder.Code, recorder.Body.String())
	}
	var orderID, customerID, reason, details string
	if err := s.db.QueryRow(ctx, `SELECT order_id,customer_id,reason,details FROM return_requests`).Scan(&orderID, &customerID, &reason, &details); err != nil {
		t.Fatal(err)
	}
	if orderID != "guest-order" || customerID != "guest-abc" || reason != "DAMAGED" || details != "Ekrani i thyer" {
		t.Fatalf("stored return = %s %s %s %q", orderID, customerID, reason, details)
	}
	if recorder := returnLink(s, http.MethodPost, token, `{"reason":"OTHER"}`); recorder.Code != 409 {
		t.Fatalf("second active return: %d, want 409", recorder.Code)
	}
	if view := readView(); view.Request == nil || view.Request.Status != "REQUESTED" || view.Request.Reason != "DAMAGED" {
		t.Fatalf("status after request: %+v", view.Request)
	}

	for name, candidate := range map[string]string{
		"plain tracking link": ordertracking.Sign(returnLinkSecret, "guest-order", time.Now().Add(time.Hour)),
		"expired":             ordertracking.SignDocuments(returnLinkSecret, "guest-order", time.Now().Add(-time.Minute)),
		"other secret":        ordertracking.SignDocuments(returnLinkSecret+"x", "guest-order", time.Now().Add(time.Hour)),
		"unknown order":       ordertracking.SignDocuments(returnLinkSecret, "missing-order", time.Now().Add(time.Hour)),
		"empty":               "",
	} {
		if recorder := returnLink(s, http.MethodGet, candidate, ""); recorder.Code != 404 {
			t.Errorf("view with %s: %d, want 404", name, recorder.Code)
		}
		if recorder := returnLink(s, http.MethodPost, candidate, `{"reason":"OTHER"}`); recorder.Code != 404 {
			t.Errorf("request with %s: %d, want 404", name, recorder.Code)
		}
	}

	// The signed-in path shares requestReturn: it still checks ownership.
	signedIn := func(customer string) int {
		request := httptest.NewRequest(http.MethodPost, "/v1/returns", strings.NewReader(`{"orderId":"account-order","reason":"OTHER"}`))
		request.Header.Set("X-Customer-ID", customer)
		recorder := httptest.NewRecorder()
		s.createReturn(recorder, request)
		return recorder.Code
	}
	if code := signedIn("guest-abc"); code != 404 {
		t.Fatalf("another customer's order: %d, want 404", code)
	}
	if code := signedIn("customer-1"); code != 201 {
		t.Fatalf("own delivered order: %d, want 201", code)
	}

	t.Setenv("ORDER_TRACKING_SECRET", "")
	if recorder := returnLink(s, http.MethodGet, token, ""); recorder.Code != 404 {
		t.Fatalf("without a configured secret: %d, want 404", recorder.Code)
	}
}
