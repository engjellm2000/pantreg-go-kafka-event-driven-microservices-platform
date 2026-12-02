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

func returnEvent(t *testing.T, s *service, eventType string) contracts.Event[contracts.ReturnStatusData] {
	t.Helper()
	var payload []byte
	if err := s.db.QueryRow(context.Background(), `SELECT payload FROM outbox WHERE payload->>'type'=$1 ORDER BY occurred_at DESC LIMIT 1`,
		eventType).Scan(&payload); err != nil {
		t.Fatalf("%s: %v", eventType, err)
	}
	var event contracts.Event[contracts.ReturnStatusData]
	if err := json.Unmarshal(payload, &event); err != nil {
		t.Fatal(err)
	}
	return event
}

// Opening a return (signed in or by guest link) and deciding it each queue
// one event for the customer's email; refused attempts queue nothing.
func TestReturnStatusEvents(t *testing.T) {
	t.Setenv("ORDER_TRACKING_SECRET", returnLinkSecret)
	s := &service{db: testdb.New(t, migrations, "migrations")}
	placeShipments(t, s, "guest-order", "guest-abc")
	placeShipments(t, s, "account-order", "customer-1")

	link := ordertracking.SignDocuments(returnLinkSecret, "guest-order", time.Now().Add(time.Hour))
	if recorder := returnLink(s, http.MethodPost, link, `{"reason":"DAMAGED"}`); recorder.Code != 409 {
		t.Fatalf("before delivery: %d", recorder.Code)
	}
	if n := countOutbox(t, s, contracts.ReturnRequested); n != 0 {
		t.Fatalf("refused request queued %d events", n)
	}

	deliver(t, s, "guest-order")
	deliver(t, s, "account-order")
	recorder := returnLink(s, http.MethodPost, link, `{"reason":"DAMAGED"}`)
	if recorder.Code != 201 {
		t.Fatalf("guest request: %d %s", recorder.Code, recorder.Body.String())
	}
	var guestReturn returnRequest
	_ = json.Unmarshal(recorder.Body.Bytes(), &guestReturn)
	requested := returnEvent(t, s, contracts.ReturnRequested)
	if requested.Key != "guest-order" || requested.Data.ReturnID != guestReturn.ID || requested.Data.OrderID != "guest-order" ||
		requested.Data.CustomerID != "guest-abc" || requested.Data.Status != "REQUESTED" || requested.Data.Reason != "DAMAGED" {
		t.Fatalf("ReturnRequested = %+v (key %q)", requested.Data, requested.Key)
	}
	if recorder := returnLink(s, http.MethodPost, link, `{"reason":"OTHER"}`); recorder.Code != 409 {
		t.Fatalf("second request: %d", recorder.Code)
	}

	signedIn := httptest.NewRequest(http.MethodPost, "/v1/returns", strings.NewReader(`{"orderId":"account-order","reason":"OTHER"}`))
	signedIn.Header.Set("X-Customer-ID", "customer-1")
	signedInRecorder := httptest.NewRecorder()
	s.createReturn(signedInRecorder, signedIn)
	if signedInRecorder.Code != 201 {
		t.Fatalf("signed-in request: %d", signedInRecorder.Code)
	}
	if n := countOutbox(t, s, contracts.ReturnRequested); n != 2 {
		t.Fatalf("ReturnRequested events = %d, want 2", n)
	}

	review := func(id, body string) int {
		request := httptest.NewRequest(http.MethodPatch, "/v1/admin/returns/"+id, strings.NewReader(body))
		request.SetPathValue("id", id)
		request.Header.Set("X-Principal-Role", "ADMIN")
		request.Header.Set("X-Customer-ID", "operator-1")
		recorder := httptest.NewRecorder()
		s.reviewReturn(recorder, request)
		return recorder.Code
	}
	if code := review(guestReturn.ID, `{"status":"REJECTED","note":"  Produkti është përdorur.  "}`); code != 200 {
		t.Fatalf("reject: %d", code)
	}
	decided := returnEvent(t, s, contracts.ReturnDecided)
	if decided.Data.ReturnID != guestReturn.ID || decided.Data.Status != "REJECTED" ||
		decided.Data.DecisionNote != "Produkti është përdorur." || decided.Data.CustomerID != "guest-abc" {
		t.Fatalf("ReturnDecided = %+v", decided.Data)
	}
	if code := review(guestReturn.ID, `{"status":"APPROVED"}`); code != 409 {
		t.Fatalf("second decision: %d, want 409", code)
	}
	if code := review(guestReturn.ID, `{"status":"REJECTED"}`); code != 400 {
		t.Fatalf("rejection without a note: %d, want 400", code)
	}
	if n := countOutbox(t, s, contracts.ReturnDecided); n != 1 {
		t.Fatalf("ReturnDecided events = %d, want 1", n)
	}
}
