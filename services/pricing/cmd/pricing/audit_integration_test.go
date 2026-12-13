//go:build integration

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shopclass/commerce/platform/testdb"
)

// Coupons are managed by administrators; each created or deactivated coupon
// is logged once, and refused or failed requests are not.
func TestCouponRolesAndAudit(t *testing.T) {
	a := &pricingApp{db: testdb.New(t, migrations, "migrations")}
	ctx := t.Context()
	call := func(handler http.HandlerFunc, method, role, code, body string) int {
		t.Helper()
		request := httptest.NewRequest(method, "/v1/admin/coupons/"+code, strings.NewReader(body))
		request.SetPathValue("code", code)
		request.Header.Set("X-Principal-Role", role)
		request.Header.Set("X-Customer-ID", "staff-1")
		recorder := httptest.NewRecorder()
		handler(recorder, request)
		return recorder.Code
	}
	audits := func(action string) (int, string) {
		t.Helper()
		var n int
		var note *string
		if err := a.db.QueryRow(ctx, `SELECT count(*),max(payload->'data'->>'note') FROM outbox WHERE topic='commerce.audit.v1'
			AND payload->'data'->>'action'=$1 AND event_key='VERA10'`, action).Scan(&n, &note); err != nil {
			t.Fatal(err)
		}
		if note == nil {
			return n, ""
		}
		return n, *note
	}
	coupon := `{"code":"vera10","percentBps":1000}`
	for _, role := range []string{"SUPPORT_AGENT", "FINANCE_AGENT", "WAREHOUSE_AGENT"} {
		if code := call(a.createCoupon, http.MethodPost, role, "", coupon); code != http.StatusForbidden {
			t.Fatalf("%s creates: %d", role, code)
		}
		if code := call(a.listCoupons, http.MethodGet, role, "", ""); code != http.StatusForbidden {
			t.Fatalf("%s lists: %d", role, code)
		}
	}
	if n, _ := audits("coupon.create"); n != 0 {
		t.Fatalf("refused coupon was logged: %d", n)
	}
	if code := call(a.createCoupon, http.MethodPost, "ADMIN", "", coupon); code != http.StatusCreated {
		t.Fatalf("admin creates: %d", code)
	}
	if code := call(a.createCoupon, http.MethodPost, "ADMIN", "", coupon); code != http.StatusConflict {
		t.Fatalf("duplicate code: %d", code)
	}
	if n, note := audits("coupon.create"); n != 1 || note != "10% off" {
		t.Fatalf("create audit rows = %d, note %q", n, note)
	}
	if code := call(a.deactivateCoupon, http.MethodPost, "ADMIN", "VERA10", ""); code != http.StatusOK {
		t.Fatalf("admin deactivates: %d", code)
	}
	if code := call(a.deactivateCoupon, http.MethodPost, "ADMIN", "VERA10", ""); code != http.StatusOK {
		t.Fatalf("deactivating again: %d", code)
	}
	if code := call(a.deactivateCoupon, http.MethodPost, "ADMIN", "NOPE", ""); code != http.StatusNotFound {
		t.Fatalf("missing coupon: %d", code)
	}
	if n, _ := audits("coupon.deactivate"); n != 1 {
		t.Fatalf("deactivate audit rows = %d", n)
	}
}
