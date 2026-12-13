//go:build integration

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopclass/commerce/platform/testdb"
)

func refundAudits(t *testing.T, db *pgxpool.Pool, action, orderID string) (int, string) {
	t.Helper()
	var n int
	var note *string
	if err := db.QueryRow(t.Context(), `SELECT count(*),max(payload->'data'->>'note') FROM outbox WHERE topic='commerce.audit.v1'
		AND payload->'data'->>'action'=$1 AND event_key=$2`, action, orderID).Scan(&n, &note); err != nil {
		t.Fatal(err)
	}
	if note == nil {
		return n, ""
	}
	return n, *note
}

// Finance staff refund; support staff cannot. A refund is logged once,
// with the payout reference, and a replay of the same request is not.
func TestRefundRolesAndAudit(t *testing.T) {
	a := &app{db: testdb.New(t, migrations, "migrations")}
	if _, err := a.db.Exec(t.Context(), `INSERT INTO payments(id,order_id,status,amount_minor,currency,customer_id,payment_method,provider_reference,provider_state)
		VALUES('pay-7','o7','CAPTURED',1500,'EUR','c1','COD','COD-o7','CAPTURED')`); err != nil {
		t.Fatal(err)
	}
	body := `{"amountMinor":500,"reason":"return","reference":"BANK-7"}`
	refund := func(role, key string) int {
		request := manualRefundRequest("o7", key, body)
		request.Header.Set("X-Principal-Role", role)
		request.Header.Set("X-Customer-ID", "staff-"+strings.ToLower(role))
		recorder := httptest.NewRecorder()
		a.manualRefund(recorder, request)
		return recorder.Code
	}
	reconciliation := func(role string) int {
		request := httptest.NewRequest(http.MethodGet, "/v1/admin/payments/reconciliation", nil)
		request.Header.Set("X-Principal-Role", role)
		recorder := httptest.NewRecorder()
		a.paymentReconciliation(recorder, request)
		return recorder.Code
	}
	for _, role := range []string{"SUPPORT_AGENT", "WAREHOUSE_AGENT"} {
		if code := refund(role, "k-"+role); code != http.StatusForbidden {
			t.Fatalf("%s refunds: %d", role, code)
		}
		if code := reconciliation(role); code != http.StatusForbidden {
			t.Fatalf("%s reads reconciliation: %d", role, code)
		}
	}
	if n, _ := refundAudits(t, a.db, "refund.manual", "o7"); n != 0 {
		t.Fatalf("refused refund was logged: %d", n)
	}
	if code := reconciliation("FINANCE_AGENT"); code != http.StatusOK {
		t.Fatalf("finance reads reconciliation: %d", code)
	}
	for range 2 {
		if code := refund("FINANCE_AGENT", "k-finance"); code != http.StatusOK {
			t.Fatalf("finance refunds: %d", code)
		}
	}
	if n, note := refundAudits(t, a.db, "refund.manual", "o7"); n != 1 || !strings.Contains(note, "MANUAL-BANK-7") || !strings.Contains(note, "5.00 EUR") {
		t.Fatalf("audit rows = %d, note %q", n, note)
	}
}

// A card refund is logged when staff start it, before the bank is called,
// so a refund the bank leaves uncertain is still in the activity log.
func TestCardRefundIsLoggedBeforeCallingTheBank(t *testing.T) {
	bank := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer bank.Close()
	provider, err := newRaiAcceptProvider("merchant", "secret", "https://shop.test/return", "https://shop.test/notify")
	if err != nil {
		t.Fatal(err)
	}
	provider.client, provider.apiURL, provider.authURL = bank.Client(), bank.URL, bank.URL
	a := &app{db: testdb.New(t, migrations, "migrations"), raiAccept: provider}
	if _, err := a.db.Exec(t.Context(), `INSERT INTO payments(id,order_id,status,amount_minor,currency,customer_id,payment_method,provider_order_id,provider_reference,provider_state)
		VALUES('pay-8','o8','CAPTURED',2000,'EUR','c1','RAIFFEISEN','bank-order-8','tx-8','CAPTURED')`); err != nil {
		t.Fatal(err)
	}
	refund := func(role string) int {
		request := httptest.NewRequest(http.MethodPost, "/v1/admin/payments/o8/refund", strings.NewReader(`{"amountMinor":2000,"reason":"Damaged item"}`))
		request.SetPathValue("orderID", "o8")
		request.Header.Set("X-Principal-Role", role)
		request.Header.Set("X-Customer-ID", "staff-1")
		request.Header.Set("Idempotency-Key", "card-"+role)
		recorder := httptest.NewRecorder()
		a.raiffeisenRefund(recorder, request)
		return recorder.Code
	}
	if code := refund("SUPPORT_AGENT"); code != http.StatusForbidden {
		t.Fatalf("support card refund: %d", code)
	}
	if n, _ := refundAudits(t, a.db, "refund.card", "o8"); n != 0 {
		t.Fatalf("refused card refund was logged: %d", n)
	}
	if code := refund("FINANCE_AGENT"); code != http.StatusBadGateway {
		t.Fatalf("finance card refund with the bank down: %d", code)
	}
	if n, note := refundAudits(t, a.db, "refund.card", "o8"); n != 1 || !strings.Contains(note, "20.00 EUR") || !strings.Contains(note, "Damaged item") {
		t.Fatalf("audit rows = %d, note %q", n, note)
	}
}
