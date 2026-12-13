//go:build integration

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shopclass/commerce/platform/testdb"
)

// Role changes go to the activity log with the role_audit row, once per
// real change; a refused or repeated change logs nothing.
func TestRoleChangesRecordAudit(t *testing.T) {
	a := &app{db: testdb.New(t, migrations, "migrations"), gatewaySecret: "gateway-secret"}
	ctx := t.Context()
	for _, id := range []string{"boss", "u1"} {
		if _, err := a.db.Exec(ctx, "INSERT INTO users(id,email,display_name,password_hash,verified_at) VALUES($1,$2,'User','x',now())",
			id, id+"@example.com"); err != nil {
			t.Fatal(err)
		}
	}
	change := func(handler http.HandlerFunc, method, actorRole, role string) int {
		t.Helper()
		request := httptest.NewRequest(method, "/v1/admin/users/u1/roles", strings.NewReader(`{"role":"`+role+`"}`))
		request.SetPathValue("id", "u1")
		request.SetPathValue("role", role)
		request.Header.Set("X-Principal-Role", actorRole)
		request.Header.Set("X-Customer-ID", "boss")
		recorder := httptest.NewRecorder()
		handler(recorder, request)
		return recorder.Code
	}
	audits := func(action string) (int, string) {
		t.Helper()
		var n int
		var note *string
		if err := a.db.QueryRow(ctx, `SELECT count(*),max(payload->'data'->>'note') FROM outbox WHERE topic='commerce.audit.v1'
			AND payload->'data'->>'action'=$1 AND event_key='u1'`, action).Scan(&n, &note); err != nil {
			t.Fatal(err)
		}
		if note == nil {
			return n, ""
		}
		return n, *note
	}
	if code := change(a.adminGrantRole, http.MethodPost, "SUPPORT_AGENT", "SUPPORT_AGENT"); code != http.StatusForbidden {
		t.Fatalf("support grants a role: %d", code)
	}
	if n, _ := audits("role.grant"); n != 0 {
		t.Fatalf("refused grant was logged: %d", n)
	}
	for range 2 {
		if code := change(a.adminGrantRole, http.MethodPost, "SUPER_ADMIN", "SUPPORT_AGENT"); code != http.StatusOK {
			t.Fatalf("grant: %d", code)
		}
	}
	if n, note := audits("role.grant"); n != 1 || note != "SUPPORT_AGENT" {
		t.Fatalf("grant audit rows = %d, note %q", n, note)
	}
	if code := change(a.adminRevokeRole, http.MethodDelete, "SUPER_ADMIN", "SUPPORT_AGENT"); code != http.StatusOK {
		t.Fatalf("revoke: %d", code)
	}
	if n, note := audits("role.revoke"); n != 1 || note != "SUPPORT_AGENT" {
		t.Fatalf("revoke audit rows = %d, note %q", n, note)
	}
}
