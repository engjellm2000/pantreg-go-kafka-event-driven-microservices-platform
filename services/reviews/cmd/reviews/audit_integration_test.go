//go:build integration

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shopclass/commerce/platform/testdb"
)

// Support agents moderate reviews; finance and warehouse staff cannot, and
// only a moderation that happened is written to the activity log.
func TestReviewModerationRolesAndAudit(t *testing.T) {
	s := &service{db: testdb.New(t, migrations, "migrations")}
	ctx := t.Context()
	if _, err := s.db.Exec(ctx, `INSERT INTO reviews(id,product_id,customer_id,rating,body,status) VALUES('r1','tv','c1',4,'Good','PENDING')`); err != nil {
		t.Fatal(err)
	}
	call := func(handler http.HandlerFunc, method, role, id, body string) int {
		t.Helper()
		request := httptest.NewRequest(method, "/v1/admin/reviews/"+id, strings.NewReader(body))
		request.SetPathValue("id", id)
		request.Header.Set("X-Principal-Role", role)
		request.Header.Set("X-Customer-ID", "staff-1")
		recorder := httptest.NewRecorder()
		handler(recorder, request)
		return recorder.Code
	}
	audits := func() (int, string) {
		t.Helper()
		var n int
		var note *string
		if err := s.db.QueryRow(ctx, `SELECT count(*),max(payload->'data'->>'note') FROM outbox WHERE topic='commerce.audit.v1'
			AND payload->'data'->>'action'='review.moderate' AND event_key='r1'`).Scan(&n, &note); err != nil {
			t.Fatal(err)
		}
		if note == nil {
			return n, ""
		}
		return n, *note
	}
	for _, role := range []string{"FINANCE_AGENT", "WAREHOUSE_AGENT", "CUSTOMER"} {
		if code := call(s.pending, http.MethodGet, role, "", ""); code != http.StatusForbidden {
			t.Fatalf("%s reads the queue: %d", role, code)
		}
		if code := call(s.moderate, http.MethodPatch, role, "r1", `{"status":"APPROVED"}`); code != http.StatusForbidden {
			t.Fatalf("%s moderates: %d", role, code)
		}
	}
	if n, _ := audits(); n != 0 {
		t.Fatalf("refused moderation was logged: %d", n)
	}
	if code := call(s.pending, http.MethodGet, "SUPPORT_AGENT", "", ""); code != http.StatusOK {
		t.Fatalf("support reads the queue: %d", code)
	}
	if code := call(s.moderate, http.MethodPatch, "SUPPORT_AGENT", "r1", `{"status":"REJECTED"}`); code != http.StatusOK {
		t.Fatalf("support moderates: %d", code)
	}
	if code := call(s.moderate, http.MethodPatch, "SUPPORT_AGENT", "missing", `{"status":"REJECTED"}`); code != http.StatusNotFound {
		t.Fatalf("missing review: %d", code)
	}
	if n, note := audits(); n != 1 || note != "REJECTED" {
		t.Fatalf("audit rows = %d, note %q", n, note)
	}
}
