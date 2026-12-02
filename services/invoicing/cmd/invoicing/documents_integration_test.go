//go:build integration

package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/ordertracking"
	"github.com/shopclass/commerce/platform/testdb"
)

const documentsSecret = "0123456789abcdef0123456789abcdef-test"

func placeAndPayAs(t *testing.T, a *app, orderID, customerID string) {
	t.Helper()
	ctx := context.Background()
	order := placedOrder(orderID)
	order.CustomerID = customerID
	inTx(t, a, func(tx pgx.Tx) error {
		if err := createDrafts(ctx, tx, order); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO captured_payments(order_id,payment_id,provider_reference) VALUES($1,'pay-'||$1,'ref')`, orderID); err != nil {
			return err
		}
		return issueDraftsForOrder(ctx, tx, orderID, "corr")
	})
}

// emailBodies returns the bodies of the queued emails, oldest first.
func emailBodies(t *testing.T, a *app) []string {
	t.Helper()
	rows, err := a.db.Query(context.Background(), `SELECT payload FROM outbox WHERE topic='commerce.notifications.v1' ORDER BY occurred_at`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	bodies := []string{}
	for rows.Next() {
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			t.Fatal(err)
		}
		var event contracts.Event[contracts.EmailRequestedData]
		if err := json.Unmarshal(payload, &event); err != nil {
			t.Fatal(err)
		}
		bodies = append(bodies, event.Data.Body)
	}
	return bodies
}

// Guest invoice and credit note emails carry a documents link that lists and
// downloads exactly that order's issued documents; account customers keep
// the account link; plain tracking links, other orders, tampered or expired
// links, and a missing secret get 404.
func TestGuestDocumentLinks(t *testing.T) {
	ctx := context.Background()
	t.Setenv("APP_PUBLIC_URL", "https://shop.example")
	t.Setenv("ORDER_TRACKING_SECRET", documentsSecret)
	a := &app{db: testdb.New(t, migrations, "migrations")}
	if _, err := a.db.Exec(ctx, `INSERT INTO seller_profiles(seller_id,store_name,legal_name,tax_number,business_address)
		VALUES('s1','Seller One','Seller One LLC','810000001','Rruga 2, Prizren')`); err != nil {
		t.Fatal(err)
	}
	placeAndPayAs(t, a, "guest-order", "guest-abc")
	placeAndPayAs(t, a, "account-order", "customer-1")
	inTx(t, a, func(tx pgx.Tx) error {
		return creditForRefund(ctx, tx, contracts.PaymentRefundedData{OrderID: "guest-order", AmountMinor: 1000,
			RemainingMinor: 2700, RefundReference: "refund-1", Currency: "EUR"}, "corr")
	})

	bodies := emailBodies(t, a)
	if len(bodies) != 4 { // guest invoice, account invoice, a guest credit note per invoice
		t.Fatalf("queued emails = %d: %q", len(bodies), bodies)
	}
	prefix := "https://shop.example/orders/track?t="
	var token string
	for i, body := range []string{bodies[0], bodies[2], bodies[3]} {
		at := strings.Index(body, prefix)
		if at < 0 || strings.Contains(body, "/account") {
			t.Fatalf("guest email %d = %q, want a documents link", i, body)
		}
		decoded, err := url.QueryUnescape(body[at+len(prefix):])
		if err != nil {
			t.Fatal(err)
		}
		if orderID, ok := ordertracking.VerifyDocuments(documentsSecret, decoded, time.Now()); !ok || orderID != "guest-order" {
			t.Fatalf("guest email %d link = %q %v", i, orderID, ok)
		}
		token = decoded
	}
	if !strings.HasSuffix(bodies[1], "https://shop.example/account") {
		t.Fatalf("account customer email = %q, want the account link", bodies[1])
	}

	list := func(token string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		a.linkedDocuments(recorder, httptest.NewRequest("GET", "/v1/invoice-documents?t="+url.QueryEscape(token), nil))
		return recorder
	}
	pdf := func(id, token string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest("GET", "/v1/invoice-documents/"+id+"/pdf?t="+url.QueryEscape(token), nil)
		request.SetPathValue("id", id)
		a.linkedDocumentPDF(recorder, request)
		return recorder
	}

	recorder := list(token)
	if recorder.Code != 200 || recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("list: %d %q", recorder.Code, recorder.Header().Get("Cache-Control"))
	}
	var documents []invoice
	if err := json.Unmarshal(recorder.Body.Bytes(), &documents); err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	for _, document := range documents {
		if document.OrderID != "guest-order" || document.Status != "ISSUED" {
			t.Fatalf("listed %+v", document)
		}
		kinds[document.DocumentType]++
	}
	if kinds["INVOICE"] != 2 || kinds["CREDIT_NOTE"] != 2 {
		t.Fatalf("listed documents = %v, want 2 invoices and 2 credit notes", kinds)
	}
	if recorder := pdf(documents[0].ID, token); recorder.Code != 200 ||
		recorder.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(recorder.Body.String(), "%PDF") {
		t.Fatalf("pdf: %d %q", recorder.Code, recorder.Header().Get("Content-Type"))
	}

	var otherInvoice string
	if err := a.db.QueryRow(ctx, `SELECT id FROM invoices WHERE order_id='account-order' LIMIT 1`).Scan(&otherInvoice); err != nil {
		t.Fatal(err)
	}
	if recorder := pdf(otherInvoice, token); recorder.Code != 404 {
		t.Fatalf("another order's invoice through this link: %d, want 404", recorder.Code)
	}
	payload, _, _ := strings.Cut(token, ".")
	for name, candidate := range map[string]string{
		"plain tracking link": ordertracking.Sign(documentsSecret, "guest-order", time.Now().Add(time.Hour)),
		"expired":             ordertracking.SignDocuments(documentsSecret, "guest-order", time.Now().Add(-time.Minute)),
		"other secret":        ordertracking.SignDocuments(documentsSecret+"x", "guest-order", time.Now().Add(time.Hour)),
		"payload only":        payload,
		"empty":               "",
	} {
		if recorder := list(candidate); recorder.Code != 404 {
			t.Errorf("list with %s: %d, want 404", name, recorder.Code)
		}
		if recorder := pdf(documents[0].ID, candidate); recorder.Code != 404 {
			t.Errorf("pdf with %s: %d, want 404", name, recorder.Code)
		}
	}
	t.Setenv("ORDER_TRACKING_SECRET", "")
	if recorder := list(token); recorder.Code != 404 {
		t.Fatalf("without a configured secret: %d, want 404", recorder.Code)
	}
}
