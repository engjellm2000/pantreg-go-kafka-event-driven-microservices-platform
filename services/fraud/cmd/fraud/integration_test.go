//go:build integration

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shopclass/commerce/platform/testdb"
)

// Only administrators decide fraud cases; a support agent can neither see
// the queue nor decide, and only decisions that happened are logged.
func TestFraudDecisionRolesAndAudit(t *testing.T) {
	a := &app{db: testdb.New(t, migrations, "migrations")}
	ctx := t.Context()
	if _, err := a.db.Exec(ctx, `INSERT INTO fraud_assessments(order_id,customer_id,total_minor,currency,item_count,score,decision,reason_codes,policy_version,created_at)
		VALUES('o1','c1',90000,'EUR',3,60,'REVIEW','["HIGH_VALUE"]','rules-v1',now())`); err != nil {
		t.Fatal(err)
	}
	call := func(handler http.HandlerFunc, method, role, body string) int {
		t.Helper()
		request := httptest.NewRequest(method, "/v1/admin/fraud/cases/o1", strings.NewReader(body))
		request.SetPathValue("orderID", "o1")
		request.Header.Set("X-Principal-Role", role)
		request.Header.Set("X-Customer-ID", "staff-"+strings.ToLower(role))
		recorder := httptest.NewRecorder()
		handler(recorder, request)
		return recorder.Code
	}
	audits := func() (int, string) {
		t.Helper()
		var n int
		var note *string
		if err := a.db.QueryRow(ctx, `SELECT count(*),max(payload->'data'->>'note') FROM outbox WHERE topic='commerce.audit.v1'
			AND payload->'data'->>'action'='fraud.allow' AND event_key='o1'`).Scan(&n, &note); err != nil {
			t.Fatal(err)
		}
		if note == nil {
			return n, ""
		}
		return n, *note
	}
	decision := `{"decision":"ALLOW","note":"Called the customer, order confirmed"}`
	for _, role := range []string{"SUPPORT_AGENT", "FINANCE_AGENT", "WAREHOUSE_AGENT"} {
		if code := call(a.listCases, http.MethodGet, role, ""); code != http.StatusForbidden {
			t.Fatalf("%s lists cases: %d", role, code)
		}
		if code := call(a.resolveCase, http.MethodPost, role, decision); code != http.StatusForbidden {
			t.Fatalf("%s decides: %d", role, code)
		}
	}
	if n, _ := audits(); n != 0 {
		t.Fatalf("refused decision was logged: %d", n)
	}
	if code := call(a.listCases, http.MethodGet, "ADMIN", ""); code != http.StatusOK {
		t.Fatalf("admin lists cases: %d", code)
	}
	if code := call(a.resolveCase, http.MethodPost, "ADMIN", decision); code != http.StatusOK {
		t.Fatalf("admin decides: %d", code)
	}
	if code := call(a.resolveCase, http.MethodPost, "ADMIN", decision); code != http.StatusConflict {
		t.Fatalf("second decision: %d", code)
	}
	if n, note := audits(); n != 1 || note != "Called the customer, order confirmed" {
		t.Fatalf("audit rows = %d, note %q", n, note)
	}
}
