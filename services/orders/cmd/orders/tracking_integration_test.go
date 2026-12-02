//go:build integration

package main

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/shopclass/commerce/platform/ordertracking"
	"github.com/shopclass/commerce/platform/testdb"
)

const trackingSecret = "0123456789abcdef0123456789abcdef-test"

func trackRequest(a *app, token string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	a.track(recorder, httptest.NewRequest("GET", "/v1/order-tracking?t="+url.QueryEscape(token), nil))
	return recorder
}

// A signed link opens exactly its order, read-only, without the customer ID;
// tampered, expired, foreign and unknown links, and a missing secret, all
// answer 404.
func TestOrderTrackingLink(t *testing.T) {
	t.Setenv("ORDER_TRACKING_SECRET", trackingSecret)
	a := &app{db: testdb.New(t, migrations, "migrations")}
	seedOrder(t, a.db, "order-a", "CONFIRMED", "ALLOW", true, true)
	seedOrder(t, a.db, "order-b", "CONFIRMED", "ALLOW", true, true)
	now := time.Now()

	recorder := trackRequest(a, ordertracking.Sign(trackingSecret, "order-a", now.Add(time.Hour)))
	if recorder.Code != 200 {
		t.Fatalf("valid link: %d %s", recorder.Code, recorder.Body.String())
	}
	var got order
	if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.ID != "order-a" || got.Status != "CONFIRMED" || len(got.Lines) != 1 {
		t.Fatalf("order = %+v", got)
	}
	if strings.Contains(recorder.Body.String(), "customer-1") || strings.Contains(recorder.Body.String(), "customerId") {
		t.Fatalf("tracking response exposes the customer: %s", recorder.Body.String())
	}
	if recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("tracking response may be cached")
	}

	valid := ordertracking.Sign(trackingSecret, "order-a", now.Add(time.Hour))
	payload, signature, _ := strings.Cut(valid, ".")
	otherPayload, _, _ := strings.Cut(ordertracking.Sign(trackingSecret, "order-b", now.Add(time.Hour)), ".")
	for name, token := range map[string]string{
		"another order's payload": otherPayload + "." + signature,
		"other secret":            ordertracking.Sign(trackingSecret+"x", "order-a", now.Add(time.Hour)),
		"expired":                 ordertracking.Sign(trackingSecret, "order-a", now.Add(-time.Minute)),
		"unknown order":           ordertracking.Sign(trackingSecret, "order-missing", now.Add(time.Hour)),
		"payload only":            payload,
		"empty":                   "",
	} {
		if recorder := trackRequest(a, token); recorder.Code != 404 {
			t.Errorf("%s: %d, want 404", name, recorder.Code)
		}
	}

	t.Setenv("ORDER_TRACKING_SECRET", "")
	if recorder := trackRequest(a, valid); recorder.Code != 404 {
		t.Fatalf("without a configured secret: %d, want 404", recorder.Code)
	}
}
