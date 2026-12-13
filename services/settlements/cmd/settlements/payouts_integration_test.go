//go:build integration

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/shopclass/commerce/platform/testdb"
)

func newSettlements(t *testing.T) *service {
	return &service{db: testdb.New(t, migrations, "migrations")}
}

func fund(t *testing.T, s *service, sellerID string, available int64) {
	t.Helper()
	if _, err := s.db.Exec(context.Background(), `INSERT INTO seller_balances(seller_id,available_minor,pending_minor,currency) VALUES($1,$2,0,'EUR')
		ON CONFLICT (seller_id,currency) DO UPDATE SET available_minor=EXCLUDED.available_minor`, sellerID, available); err != nil {
		t.Fatal(err)
	}
}

func available(t *testing.T, s *service, sellerID string) int64 {
	t.Helper()
	var amount int64
	if err := s.db.QueryRow(context.Background(), `SELECT available_minor FROM seller_balances WHERE seller_id=$1`, sellerID).Scan(&amount); err != nil {
		t.Fatal(err)
	}
	return amount
}

func asRole(handler http.HandlerFunc, role, key, id, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/v1/admin/payouts", strings.NewReader(body))
	request.SetPathValue("id", id)
	request.Header.Set("X-Principal-Role", role)
	request.Header.Set("X-Customer-ID", "staff-"+strings.ToLower(role))
	request.Header.Set("X-Customer-Email", strings.ToLower(role)+"@pantreg.example")
	if key != "" {
		request.Header.Set("Idempotency-Key", key)
	}
	recorder := httptest.NewRecorder()
	handler(recorder, request)
	return recorder
}

func decodePayout(t *testing.T, recorder *httptest.ResponseRecorder, want int) payout {
	t.Helper()
	var p payout
	if recorder.Code != want || json.Unmarshal(recorder.Body.Bytes(), &p) != nil {
		t.Fatalf("status %d (want %d): %s", recorder.Code, want, recorder.Body)
	}
	return p
}

func count(t *testing.T, s *service, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

const payoutBody = `{"sellerId":"s1","amountMinor":1500,"currency":"eur"}`

func TestPayoutCreateIsIdempotent(t *testing.T) {
	s := newSettlements(t)
	fund(t, s, "s1", 5000)
	if recorder := asRole(s.createPayout, "FINANCE_AGENT", "", "", payoutBody); recorder.Code != http.StatusBadRequest {
		t.Fatalf("no key: %d", recorder.Code)
	}
	first := decodePayout(t, asRole(s.createPayout, "FINANCE_AGENT", "k1", "", payoutBody), http.StatusCreated)
	again := decodePayout(t, asRole(s.createPayout, "FINANCE_AGENT", "k1", "", payoutBody), http.StatusOK)
	if first.ID == "" || again.ID != first.ID || first.Status != "CREATED" || first.AmountMinor != 1500 || first.Currency != "EUR" {
		t.Fatalf("first %+v, again %+v", first, again)
	}

	// A double click: two requests with one key at the same moment.
	var wg sync.WaitGroup
	codes := make([]int, 2)
	ids := make([]string, 2)
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			recorder := asRole(s.createPayout, "FINANCE_AGENT", "k2", "", `{"sellerId":"s1","amountMinor":1000,"currency":"EUR"}`)
			var p payout
			_ = json.Unmarshal(recorder.Body.Bytes(), &p)
			codes[i], ids[i] = recorder.Code, p.ID
		}()
	}
	wg.Wait()
	if codes[0]+codes[1] != http.StatusCreated+http.StatusOK || ids[0] == "" || ids[0] != ids[1] {
		t.Fatalf("concurrent requests: %v %v", codes, ids)
	}
	if got := available(t, s, "s1"); got != 2500 {
		t.Fatalf("available = %d, want 2500 (each payout debited once)", got)
	}
	if n := count(t, s, `SELECT count(*) FROM payout_batches`); n != 2 {
		t.Fatalf("payouts = %d", n)
	}
	if n := count(t, s, `SELECT count(*) FROM ledger_entries WHERE entry_type='PAYOUT'`); n != 2 {
		t.Fatalf("payout ledger entries = %d", n)
	}
	if n := count(t, s, `SELECT count(*) FROM outbox WHERE topic='commerce.audit.v1' AND payload->'data'->>'action'='payout.create'`); n != 2 {
		t.Fatalf("audit rows = %d", n)
	}
}

func TestPayoutKeyReuseConflict(t *testing.T) {
	s := newSettlements(t)
	fund(t, s, "s1", 5000)
	decodePayout(t, asRole(s.createPayout, "ADMIN", "k1", "", payoutBody), http.StatusCreated)
	recorder := asRole(s.createPayout, "ADMIN", "k1", "", `{"sellerId":"s1","amountMinor":2000,"currency":"EUR"}`)
	if recorder.Code != http.StatusConflict || !strings.Contains(recorder.Body.String(), "idempotency key reused with a different request") {
		t.Fatalf("reused key: %d %s", recorder.Code, recorder.Body)
	}
	recorder = asRole(s.createPayout, "ADMIN", "k3", "", `{"sellerId":"s1","amountMinor":99999,"currency":"EUR"}`)
	if recorder.Code != http.StatusConflict || !strings.Contains(recorder.Body.String(), "insufficient available balance") {
		t.Fatalf("too large: %d %s", recorder.Code, recorder.Body)
	}
	if got := available(t, s, "s1"); got != 3500 {
		t.Fatalf("available = %d, want 3500", got)
	}
	if n := count(t, s, `SELECT count(*) FROM payout_batches WHERE idempotency_key='k3'`); n != 0 {
		t.Fatalf("refused payout was stored")
	}
}

func TestPayoutPaidOnce(t *testing.T) {
	s := newSettlements(t)
	fund(t, s, "s1", 5000)
	created := decodePayout(t, asRole(s.createPayout, "FINANCE_AGENT", "k1", "", payoutBody), http.StatusCreated)
	if recorder := asRole(s.markPayoutPaid, "FINANCE_AGENT", "", created.ID, `{"bankReference":"ab"}`); recorder.Code != http.StatusBadRequest {
		t.Fatalf("short reference: %d", recorder.Code)
	}
	paid := decodePayout(t, asRole(s.markPayoutPaid, "FINANCE_AGENT", "", created.ID, `{"bankReference":" BKT-2026-0001 "}`), http.StatusOK)
	if paid.Status != "PAID" || paid.BankReference != "BKT-2026-0001" || paid.PaidAt == nil {
		t.Fatalf("paid = %+v", paid)
	}
	recorder := asRole(s.markPayoutPaid, "FINANCE_AGENT", "", created.ID, `{"bankReference":"BKT-2026-0002"}`)
	if recorder.Code != http.StatusConflict || !strings.Contains(recorder.Body.String(), "payout is not open") {
		t.Fatalf("second paid: %d %s", recorder.Code, recorder.Body)
	}
	if recorder := asRole(s.markPayoutPaid, "FINANCE_AGENT", "", "missing", `{"bankReference":"BKT-2026-0003"}`); recorder.Code != http.StatusNotFound {
		t.Fatalf("missing payout: %d", recorder.Code)
	}
	if n := count(t, s, `SELECT count(*) FROM outbox WHERE payload->>'type'='commerce.settlements.v1.SettlementUpdated'
		AND payload->'data'->>'status'='PAID' AND payload->'data'->>'bankReference'='BKT-2026-0001'`); n != 1 {
		t.Fatalf("SettlementUpdated events = %d", n)
	}
	if n := count(t, s, `SELECT count(*) FROM outbox WHERE topic='commerce.audit.v1' AND payload->'data'->>'action'='payout.paid'
		AND event_key=$1`, created.ID); n != 1 {
		t.Fatalf("audit rows = %d", n)
	}
	if got := available(t, s, "s1"); got != 3500 {
		t.Fatalf("available = %d, want 3500", got)
	}
}

func TestPayoutCancelReturnsBalance(t *testing.T) {
	s := newSettlements(t)
	fund(t, s, "s1", 5000)
	created := decodePayout(t, asRole(s.createPayout, "FINANCE_AGENT", "k1", "", payoutBody), http.StatusCreated)
	if got := available(t, s, "s1"); got != 3500 {
		t.Fatalf("available after create = %d", got)
	}
	if recorder := asRole(s.cancelPayout, "FINANCE_AGENT", "", created.ID, `{"reason":"no"}`); recorder.Code != http.StatusBadRequest {
		t.Fatalf("short reason: %d", recorder.Code)
	}
	cancelled := decodePayout(t, asRole(s.cancelPayout, "FINANCE_AGENT", "", created.ID, `{"reason":"IBAN i gabuar"}`), http.StatusOK)
	if cancelled.Status != "CANCELLED" || cancelled.Note != "IBAN i gabuar" {
		t.Fatalf("cancelled = %+v", cancelled)
	}
	if got := available(t, s, "s1"); got != 5000 {
		t.Fatalf("available after cancel = %d, want 5000", got)
	}
	rows, err := s.db.Query(context.Background(), `SELECT entry_type,amount_minor FROM ledger_entries WHERE reference_id=$1 ORDER BY created_at,entry_type DESC`, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	var entries []string
	for rows.Next() {
		var kind string
		var amount int64
		if err := rows.Scan(&kind, &amount); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, kind+" "+itoa(amount))
	}
	rows.Close()
	if strings.Join(entries, ",") != "PAYOUT -1500,CORRECTION 1500" {
		t.Fatalf("ledger = %v", entries)
	}
	if recorder := asRole(s.cancelPayout, "FINANCE_AGENT", "", created.ID, `{"reason":"IBAN i gabuar"}`); recorder.Code != http.StatusConflict {
		t.Fatalf("second cancel: %d", recorder.Code)
	}
	paidOne := decodePayout(t, asRole(s.createPayout, "FINANCE_AGENT", "k2", "", payoutBody), http.StatusCreated)
	decodePayout(t, asRole(s.markPayoutPaid, "FINANCE_AGENT", "", paidOne.ID, `{"bankReference":"BKT-1"}`), http.StatusOK)
	if recorder := asRole(s.cancelPayout, "FINANCE_AGENT", "", paidOne.ID, `{"reason":"Too late"}`); recorder.Code != http.StatusConflict {
		t.Fatalf("cancel paid payout: %d", recorder.Code)
	}
	if n := count(t, s, `SELECT count(*) FROM outbox WHERE payload->>'type'='commerce.settlements.v1.SettlementUpdated'
		AND payload->'data'->>'status'='CANCELLED' AND payload->'data'->>'note'='IBAN i gabuar'`); n != 1 {
		t.Fatalf("SettlementUpdated (cancelled) events = %d", n)
	}
	if n := count(t, s, `SELECT count(*) FROM outbox WHERE topic='commerce.audit.v1' AND payload->'data'->>'action'='payout.cancel'`); n != 1 {
		t.Fatalf("audit rows = %d", n)
	}
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestFinanceCanPayButSupportCannot(t *testing.T) {
	s := newSettlements(t)
	fund(t, s, "s1", 5000)
	get := func(handler http.HandlerFunc, role string) int {
		request := httptest.NewRequest(http.MethodGet, "/v1/admin/payouts?status=CREATED", nil)
		request.Header.Set("X-Principal-Role", role)
		recorder := httptest.NewRecorder()
		handler(recorder, request)
		return recorder.Code
	}
	for _, role := range []string{"SUPPORT_AGENT", "WAREHOUSE_AGENT", "CUSTOMER"} {
		if recorder := asRole(s.createPayout, role, "k-"+role, "", payoutBody); recorder.Code != http.StatusForbidden {
			t.Fatalf("%s create: %d", role, recorder.Code)
		}
		if code := get(s.listPayouts, role); code != http.StatusForbidden {
			t.Fatalf("%s list: %d", role, code)
		}
		if code := get(s.balances, role); code != http.StatusForbidden {
			t.Fatalf("%s balances: %d", role, code)
		}
	}
	created := decodePayout(t, asRole(s.createPayout, "FINANCE_AGENT", "k1", "", payoutBody), http.StatusCreated)
	if code := get(s.balances, "FINANCE_AGENT"); code != http.StatusOK {
		t.Fatalf("finance balances: %d", code)
	}
	request := httptest.NewRequest(http.MethodGet, "/v1/admin/payouts?status=CREATED&sellerId=s1", nil)
	request.Header.Set("X-Principal-Role", "FINANCE_AGENT")
	recorder := httptest.NewRecorder()
	s.listPayouts(recorder, request)
	var page struct {
		Items []payout `json:"items"`
	}
	if recorder.Code != http.StatusOK || json.Unmarshal(recorder.Body.Bytes(), &page) != nil || len(page.Items) != 1 || page.Items[0].ID != created.ID {
		t.Fatalf("finance list: %d %s", recorder.Code, recorder.Body)
	}
	if code := get(func(w http.ResponseWriter, r *http.Request) {
		r.URL.RawQuery = "status=LOST"
		s.listPayouts(w, r)
	}, "FINANCE_AGENT"); code != http.StatusBadRequest {
		t.Fatalf("unknown status: %d", code)
	}
}

func TestSellerEarningsListsPayouts(t *testing.T) {
	sellers := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-User-ID") != "owner-1" {
			http.Error(w, "not a seller", http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(`{"sellerId":"s1","sellerName":"Dyqani","termsAccepted":true}`))
	}))
	defer sellers.Close()
	t.Setenv("SELLERS_URL", sellers.URL)
	t.Setenv("AUTH_GATEWAY_SECRET", "secret")
	s := newSettlements(t)
	fund(t, s, "s1", 5000)
	fund(t, s, "s2", 5000)
	paid := decodePayout(t, asRole(s.createPayout, "FINANCE_AGENT", "k1", "", payoutBody), http.StatusCreated)
	decodePayout(t, asRole(s.markPayoutPaid, "FINANCE_AGENT", "", paid.ID, `{"bankReference":"BKT-2026-0001"}`), http.StatusOK)
	cancelled := decodePayout(t, asRole(s.createPayout, "FINANCE_AGENT", "k2", "", payoutBody), http.StatusCreated)
	decodePayout(t, asRole(s.cancelPayout, "FINANCE_AGENT", "", cancelled.ID, `{"reason":"Kontroll i brendshëm"}`), http.StatusOK)
	decodePayout(t, asRole(s.createPayout, "FINANCE_AGENT", "k3", "", `{"sellerId":"s2","amountMinor":700,"currency":"EUR"}`), http.StatusCreated)

	request := httptest.NewRequest(http.MethodGet, "/v1/seller/earnings", nil)
	request.Header.Set("X-Customer-ID", "owner-1")
	recorder := httptest.NewRecorder()
	s.sellerEarnings(recorder, request)
	var earnings struct {
		Payouts []map[string]any `json:"payouts"`
	}
	if recorder.Code != http.StatusOK || json.Unmarshal(recorder.Body.Bytes(), &earnings) != nil {
		t.Fatalf("earnings: %d %s", recorder.Code, recorder.Body)
	}
	if len(earnings.Payouts) != 2 || earnings.Payouts[0]["id"] != cancelled.ID || earnings.Payouts[1]["bankReference"] != "BKT-2026-0001" {
		t.Fatalf("payouts = %v", earnings.Payouts)
	}
	if _, hasNote := earnings.Payouts[0]["note"]; hasNote {
		t.Fatalf("the seller sees the internal cancellation note: %v", earnings.Payouts[0])
	}
}
