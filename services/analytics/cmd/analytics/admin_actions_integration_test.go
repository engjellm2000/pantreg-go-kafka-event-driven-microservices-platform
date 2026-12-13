//go:build integration

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/testdb"
)

func adminActionEvent(id, actorEmail, action, targetType, targetID string, at time.Time) []byte {
	raw, _ := json.Marshal(contracts.Event[contracts.AdminActionData]{
		ID: id, Type: contracts.AdminActionRecorded, Version: 1, OccurredAt: at, CorrelationID: "c", Key: targetID,
		Data: contracts.AdminActionData{ActorID: "actor-" + actorEmail, ActorRole: "ADMIN", ActorEmail: actorEmail,
			Action: action, TargetType: targetType, TargetID: targetID, Note: "note " + id},
	})
	return raw
}

func auditPage(t *testing.T, a *app, role string, query url.Values) (int, auditPageResponse) {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/v1/admin/audit?"+query.Encode(), nil)
	request.Header.Set("X-Principal-Role", role)
	recorder := httptest.NewRecorder()
	a.adminAudit(recorder, request)
	var page auditPageResponse
	if recorder.Code == http.StatusOK {
		if err := json.Unmarshal(recorder.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
	}
	return recorder.Code, page
}

func TestAdminActionProjectionIsIdempotent(t *testing.T) {
	a := &app{db: testdb.New(t, migrations, "migrations")}
	raw := adminActionEvent("e1", "ana@pantreg.example", "payout.paid", "payout", "p1", time.Now())
	for range 2 {
		if err := a.recordAdminAction(t.Context(), raw); err != nil {
			t.Fatal(err)
		}
	}
	var rows int
	if err := a.db.QueryRow(t.Context(), `SELECT count(*) FROM admin_actions`).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("rows = %d (%v), want 1", rows, err)
	}
}

func TestAuditListFiltersAndPages(t *testing.T) {
	a := &app{db: testdb.New(t, migrations, "migrations")}
	start := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	for i := range 55 {
		action, email := "return.approve", "ana@pantreg.example"
		if i%5 == 0 {
			action, email = "payout.create", "Besa@Pantreg.example"
		}
		raw := adminActionEvent(fmt.Sprintf("e%02d", i), email, action, "order", fmt.Sprintf("o%02d", i), start.Add(time.Duration(i)*time.Minute))
		if err := a.recordAdminAction(t.Context(), raw); err != nil {
			t.Fatal(err)
		}
	}

	status, first := auditPage(t, a, "ADMIN", url.Values{})
	if status != 200 || len(first.Items) != 50 || first.NextCursor == "" || first.Items[0].ID != "e54" {
		t.Fatalf("first page: %d, %d items, cursor %q, first %+v", status, len(first.Items), first.NextCursor, first.Items[0])
	}
	_, second := auditPage(t, a, "ADMIN", url.Values{"cursor": {first.NextCursor}})
	if len(second.Items) != 5 || second.NextCursor != "" || second.Items[4].ID != "e00" {
		t.Fatalf("second page: %d items, cursor %q", len(second.Items), second.NextCursor)
	}

	_, byActor := auditPage(t, a, "SUPER_ADMIN", url.Values{"actor": {"besa@pantreg.example"}})
	if len(byActor.Items) != 11 || byActor.Items[0].ActorEmail != "Besa@Pantreg.example" {
		t.Fatalf("actor filter: %d items", len(byActor.Items))
	}
	_, byAction := auditPage(t, a, "ADMIN", url.Values{"action": {"return.approve"}})
	if len(byAction.Items) != 44 {
		t.Fatalf("action filter: %d items, want 44", len(byAction.Items))
	}
	_, byTarget := auditPage(t, a, "ADMIN", url.Values{"targetType": {"order"}, "targetId": {"o07"}})
	if len(byTarget.Items) != 1 || byTarget.Items[0].Note != "note e07" {
		t.Fatalf("target filter: %+v", byTarget.Items)
	}
	if status, _ := auditPage(t, a, "ADMIN", url.Values{"cursor": {"not-a-cursor"}}); status != 400 {
		t.Fatalf("bad cursor status = %d, want 400", status)
	}
}

func TestAdminActionsSurvivePurge(t *testing.T) {
	a := &app{db: testdb.New(t, migrations, "migrations")}
	raw := adminActionEvent("old", "ana@pantreg.example", "seller.suspend", "seller", "s1", time.Now().AddDate(0, 0, -400))
	if err := a.recordAdminAction(t.Context(), raw); err != nil {
		t.Fatal(err)
	}
	a.pruneOnce(t.Context())
	var rows int
	if err := a.db.QueryRow(t.Context(), `SELECT count(*) FROM admin_actions`).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("rows after purge = %d (%v), want 1", rows, err)
	}
}

func TestAuditRequiresPermission(t *testing.T) {
	a := &app{db: testdb.New(t, migrations, "migrations")}
	for _, role := range []string{"SUPPORT_AGENT", "FINANCE_AGENT", "CUSTOMER", ""} {
		want := http.StatusForbidden
		if role == "" {
			want = http.StatusUnauthorized // nobody signed in
		}
		if status, _ := auditPage(t, a, role, url.Values{}); status != want {
			t.Errorf("%q: status %d, want %d", role, status, want)
		}
	}
}
