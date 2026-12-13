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

	"github.com/shopclass/commerce/platform/testdb"
)

const (
	gatewaySecret = "gateway-secret-for-tests"
	kosovoIBAN    = "XK051212012345678906"
	application   = `{"legalName":"Dyqani Sh.p.k.","storeName":"Dyqani","taxNumber":"810000001","businessAddress":"Rruga B, Prishtinë","contactEmail":"shop@example.com"`
	terms         = `,"termsVersion":"2026-12"`
)

type caller struct{ user, role, email string }

var admin = caller{user: "staff-admin", role: "ADMIN", email: "admin@pantreg.example"}

func newSellers(t *testing.T) *app {
	return &app{db: testdb.New(t, migrations, "migrations"), internalSecret: gatewaySecret}
}

func send(handler http.HandlerFunc, method, target, id string, as caller, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	request.SetPathValue("id", id)
	for header, value := range map[string]string{"X-Customer-ID": as.user, "X-Principal-Role": as.role, "X-Customer-Email": as.email} {
		if value != "" {
			request.Header.Set(header, value)
		}
	}
	recorder := httptest.NewRecorder()
	handler(recorder, request)
	return recorder
}

func applyAs(t *testing.T, a *app, user, extra string) string {
	t.Helper()
	recorder := send(a.apply, http.MethodPost, "/v1/seller/applications", "", caller{user: user, role: "CUSTOMER"}, application+extra+`}`)
	var created seller
	if recorder.Code != http.StatusCreated || json.Unmarshal(recorder.Body.Bytes(), &created) != nil {
		t.Fatalf("apply: %d %s", recorder.Code, recorder.Body)
	}
	return created.ID
}

func outboxRows(t *testing.T, a *app, topic string) []string {
	t.Helper()
	rows, err := a.db.Query(context.Background(), `SELECT payload->>'type',event_key,COALESCE(payload->'data'->>'action',''),COALESCE(payload->'data'->>'actorEmail','')
		FROM outbox WHERE topic=$1 ORDER BY occurred_at,id`, topic)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var typ, key, action, email string
		if err := rows.Scan(&typ, &key, &action, &email); err != nil {
			t.Fatal(err)
		}
		out = append(out, strings.TrimSpace(strings.Join([]string{typ[strings.LastIndex(typ, ".")+1:], key, action, email}, " ")))
	}
	return out
}

func TestApplyRequiresTerms(t *testing.T) {
	a := newSellers(t)
	for name, extra := range map[string]string{"missing": "", "blank": `,"termsVersion":"  "`, "too long": `,"termsVersion":"` + strings.Repeat("v", 33) + `"`} {
		recorder := send(a.apply, http.MethodPost, "/v1/seller/applications", "", caller{user: "u1"}, application+extra+`}`)
		if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "accept the seller terms") {
			t.Fatalf("%s: %d %s", name, recorder.Code, recorder.Body)
		}
	}
	applyAs(t, a, "u1", terms)
	recorder := send(a.dashboard, http.MethodGet, "/v1/seller/dashboard", "", caller{user: "u1"}, "")
	var dashboard struct {
		TermsVersion    string     `json:"termsVersion"`
		TermsAcceptedAt *time.Time `json:"termsAcceptedAt"`
	}
	if recorder.Code != 200 || json.Unmarshal(recorder.Body.Bytes(), &dashboard) != nil || dashboard.TermsVersion != "2026-12" || dashboard.TermsAcceptedAt == nil {
		t.Fatalf("dashboard: %d %s", recorder.Code, recorder.Body)
	}
}

func TestPayoutAccountOwnerOnly(t *testing.T) {
	a := newSellers(t)
	ctx := context.Background()
	sellerID := applyAs(t, a, "owner-1", terms)
	owner := caller{user: "owner-1", role: "CUSTOMER"}
	put := func(as caller, body string) *httptest.ResponseRecorder {
		return send(a.putPayoutAccount, http.MethodPut, "/v1/seller/payout-account", "", as, body)
	}
	get := func() (int, payoutAccountView) {
		recorder := send(a.getPayoutAccount, http.MethodGet, "/v1/seller/payout-account", "", owner, "")
		var view payoutAccountView
		_ = json.Unmarshal(recorder.Body.Bytes(), &view)
		return recorder.Code, view
	}
	valid := `{"iban":"xk05 1212 0123 4567 8906","accountHolder":"Dyqani Sh.p.k."}`

	if code, _ := get(); code != http.StatusNotFound {
		t.Fatalf("no account yet: %d", code)
	}
	for name, tc := range map[string]struct {
		as   caller
		body string
		want int
	}{
		"signed out":      {caller{}, valid, 401},
		"someone else":    {caller{user: "someone-else", role: "CUSTOMER"}, valid, 403},
		"bad checksum":    {owner, `{"iban":"XK051212012345678907","accountHolder":"Dyqani Sh.p.k."}`, 400},
		"no holder":       {owner, `{"iban":"` + kosovoIBAN + `","accountHolder":" "}`, 400},
		"malformed body":  {owner, `{"iban":`, 400},
		"unknown country": {owner, `{"iban":"ZZ391212012345678906","accountHolder":"Dyqani Sh.p.k."}`, 400},
	} {
		if recorder := put(tc.as, tc.body); recorder.Code != tc.want {
			t.Fatalf("%s: %d %s, want %d", name, recorder.Code, recorder.Body, tc.want)
		}
	}
	recorder := put(owner, valid)
	if recorder.Code != 200 || strings.Contains(recorder.Body.String(), kosovoIBAN) {
		t.Fatalf("valid: %d %s", recorder.Code, recorder.Body)
	}
	code, view := get()
	if code != 200 || view.MaskedIBAN != "XK05 •••• •••• •••• 8906" || view.AccountHolder != "Dyqani Sh.p.k." || view.UpdatedAt.IsZero() {
		t.Fatalf("read back: %d %+v", code, view)
	}
	var stored, updatedBy string
	if err := a.db.QueryRow(ctx, `SELECT iban,updated_by FROM seller_payout_accounts WHERE seller_id=$1`, sellerID).Scan(&stored, &updatedBy); err != nil ||
		stored != kosovoIBAN || updatedBy != "owner-1" {
		t.Fatalf("stored %q by %q (%v)", stored, updatedBy, err)
	}

	// A second account replaces the first; each change is announced with
	// the last four characters only.
	if recorder := put(owner, `{"iban":"AL47212110090000000235698741","accountHolder":"Dyqani Sh.p.k."}`); recorder.Code != 200 {
		t.Fatalf("change: %d %s", recorder.Code, recorder.Body)
	}
	rows, err := a.db.Query(ctx, `SELECT payload::text,payload->'data'->>'ibanLast4',payload->'data'->>'contactEmail',event_key
		FROM outbox WHERE payload->>'type'='marketplace.sellers.v1.SellerPayoutAccountChanged' ORDER BY occurred_at`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var last4s []string
	for rows.Next() {
		var payload, last4, email, key string
		if err := rows.Scan(&payload, &last4, &email, &key); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(payload, kosovoIBAN) || strings.Contains(payload, "AL47212110090000000235698741") || email != "shop@example.com" || key != sellerID {
			t.Fatalf("event payload %s key %s", payload, key)
		}
		last4s = append(last4s, last4)
	}
	if strings.Join(last4s, ",") != "8906,8741" {
		t.Fatalf("announced %v", last4s)
	}

	// A suspended shop cannot redirect its payouts.
	if _, err := a.db.Exec(ctx, `UPDATE sellers SET status='SUSPENDED' WHERE id=$1`, sellerID); err != nil {
		t.Fatal(err)
	}
	if recorder := put(owner, valid); recorder.Code != http.StatusForbidden {
		t.Fatalf("suspended: %d %s", recorder.Code, recorder.Body)
	}
}

func TestReinstateRestoresApproval(t *testing.T) {
	a := newSellers(t)
	sellerID := applyAs(t, a, "owner-1", terms)
	support := caller{user: "staff-support", role: "SUPPORT_AGENT", email: "support@pantreg.example"}
	finance := caller{user: "staff-finance", role: "FINANCE_AGENT", email: "finance@pantreg.example"}
	for _, step := range []struct {
		name    string
		handler http.HandlerFunc
		as      caller
		want    int
	}{
		{"support approve", a.approve, support, 403},
		{"approve", a.approve, admin, 200},
		{"finance suspend", a.suspend, finance, 403},
		{"suspend", a.suspend, admin, 200},
		{"support reinstate", a.reinstate, support, 403},
		{"reinstate", a.reinstate, admin, 200},
		{"reinstate twice", a.reinstate, admin, 404},
	} {
		recorder := send(step.handler, http.MethodPost, "/v1/admin/sellers/"+sellerID, sellerID, step.as, "")
		if recorder.Code != step.want {
			t.Fatalf("%s: %d %s", step.name, recorder.Code, recorder.Body)
		}
		if step.name == "reinstate twice" && !strings.Contains(recorder.Body.String(), "suspended seller not found") {
			t.Fatalf("reinstate twice: %s", recorder.Body)
		}
	}
	var status string
	if err := a.db.QueryRow(context.Background(), `SELECT status FROM sellers WHERE id=$1`, sellerID).Scan(&status); err != nil || status != "APPROVED" {
		t.Fatalf("status %q (%v)", status, err)
	}
	events := outboxRows(t, a, "marketplace.sellers.v1")
	if len(events) != 4 || events[3] != "SellerReinstated "+sellerID {
		t.Fatalf("seller events %q", events)
	}
	want := []string{
		"AdminActionRecorded " + sellerID + " seller.approve admin@pantreg.example",
		"AdminActionRecorded " + sellerID + " seller.suspend admin@pantreg.example",
		"AdminActionRecorded " + sellerID + " seller.reinstate admin@pantreg.example",
	}
	if got := outboxRows(t, a, "commerce.audit.v1"); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("audit rows:\n%s", strings.Join(got, "\n"))
	}
}

func TestAdminSellerDetailShowsPayoutAccountToFinance(t *testing.T) {
	a := newSellers(t)
	withAccount := applyAs(t, a, "owner-1", terms)
	without := applyAs(t, a, "owner-2", terms)
	if recorder := send(a.putPayoutAccount, http.MethodPut, "/v1/seller/payout-account", "", caller{user: "owner-1"},
		`{"iban":"`+kosovoIBAN+`","accountHolder":"Dyqani Sh.p.k."}`); recorder.Code != 200 {
		t.Fatalf("payout account: %d %s", recorder.Code, recorder.Body)
	}
	finance := caller{user: "staff-finance", role: "FINANCE_AGENT"}
	detail := func(id string) adminSeller {
		t.Helper()
		recorder := send(a.adminSeller, http.MethodGet, "/v1/admin/sellers/"+id, id, finance, "")
		var out adminSeller
		if recorder.Code != 200 || json.Unmarshal(recorder.Body.Bytes(), &out) != nil {
			t.Fatalf("detail %s: %d %s", id, recorder.Code, recorder.Body)
		}
		return out
	}
	got := detail(withAccount)
	if got.PayoutAccount == nil || got.PayoutAccount.IBAN != kosovoIBAN || got.PayoutAccount.AccountHolder != "Dyqani Sh.p.k." ||
		got.ContactEmail != "shop@example.com" || got.TaxNumber != "810000001" || got.BusinessAddress != "Rruga B, Prishtinë" ||
		got.TermsAcceptedAt == nil || got.CreatedAt.IsZero() || got.Status != "PENDING" {
		t.Fatalf("detail = %+v", got)
	}
	if other := detail(without); other.PayoutAccount != nil {
		t.Fatalf("seller without account: %+v", other.PayoutAccount)
	}
	recorder := send(a.list, http.MethodGet, "/v1/admin/sellers", "", finance, "")
	var list []adminSeller
	if recorder.Code != 200 || json.Unmarshal(recorder.Body.Bytes(), &list) != nil || len(list) != 2 {
		t.Fatalf("list: %d %s", recorder.Code, recorder.Body)
	}
	for _, item := range list {
		if (item.ID == withAccount) != (item.PayoutAccount != nil) {
			t.Fatalf("list item %s account %+v", item.ID, item.PayoutAccount)
		}
	}
	support := caller{user: "staff-support", role: "SUPPORT_AGENT"}
	if recorder := send(a.adminSeller, http.MethodGet, "/v1/admin/sellers/"+withAccount, withAccount, support, ""); recorder.Code != 403 {
		t.Fatalf("support detail: %d", recorder.Code)
	}
	if recorder := send(a.list, http.MethodGet, "/v1/admin/sellers", "", support, ""); recorder.Code != 403 {
		t.Fatalf("support list: %d", recorder.Code)
	}
	if recorder := send(a.adminSeller, http.MethodGet, "/v1/admin/sellers/missing", "missing", finance, ""); recorder.Code != 404 {
		t.Fatalf("missing seller: %d", recorder.Code)
	}
}

func TestResolveReportsTerms(t *testing.T) {
	a := newSellers(t)
	ctx := context.Background()
	accepted := applyAs(t, a, "owner-1", terms)
	if recorder := send(a.approve, http.MethodPost, "/v1/admin/sellers/"+accepted, accepted, admin, ""); recorder.Code != 200 {
		t.Fatalf("approve: %d %s", recorder.Code, recorder.Body)
	}
	// A shop approved before seller terms existed.
	for _, sql := range []string{
		`INSERT INTO sellers(id,legal_name,store_name,status) VALUES('legacy','Legacy Sh.p.k.','Legacy','APPROVED')`,
		`INSERT INTO seller_users(seller_id,user_id,seller_role) VALUES('legacy','owner-legacy','OWNER')`,
	} {
		if _, err := a.db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	resolve := func(header, value string) map[string]any {
		t.Helper()
		request := httptest.NewRequest(http.MethodGet, "/internal/seller/resolve", nil)
		request.Header.Set("X-Gateway-Auth", gatewaySecret)
		request.Header.Set(header, value)
		recorder := httptest.NewRecorder()
		a.resolve(recorder, request)
		var out map[string]any
		if recorder.Code != 200 || json.Unmarshal(recorder.Body.Bytes(), &out) != nil {
			t.Fatalf("resolve %s=%s: %d %s", header, value, recorder.Code, recorder.Body)
		}
		return out
	}
	if got := resolve("X-User-ID", "owner-1"); got["termsAccepted"] != true || got["sellerId"] != accepted {
		t.Fatalf("accepted shop: %v", got)
	}
	if got := resolve("X-User-ID", "owner-legacy"); got["termsAccepted"] != false || got["sellerId"] != "legacy" {
		t.Fatalf("legacy shop: %v", got)
	}
	if got := resolve("X-Seller-ID", "legacy"); got["termsAccepted"] != false {
		t.Fatalf("legacy shop by ID: %v", got)
	}

	legacyOwner := caller{user: "owner-legacy", role: "SELLER"}
	if recorder := send(a.acceptTerms, http.MethodPost, "/v1/seller/terms", "", legacyOwner, `{"version":" "}`); recorder.Code != 400 {
		t.Fatalf("blank version: %d", recorder.Code)
	}
	if recorder := send(a.acceptTerms, http.MethodPost, "/v1/seller/terms", "", caller{user: "nobody"}, `{"version":"2026-12"}`); recorder.Code != 403 {
		t.Fatalf("user without a shop: %d", recorder.Code)
	}
	recorder := send(a.acceptTerms, http.MethodPost, "/v1/seller/terms", "", legacyOwner, `{"version":"2026-12"}`)
	var accept struct {
		TermsVersion    string     `json:"termsVersion"`
		TermsAcceptedAt *time.Time `json:"termsAcceptedAt"`
	}
	if recorder.Code != 200 || json.Unmarshal(recorder.Body.Bytes(), &accept) != nil || accept.TermsVersion != "2026-12" || accept.TermsAcceptedAt == nil {
		t.Fatalf("accept terms: %d %s", recorder.Code, recorder.Body)
	}
	if got := resolve("X-User-ID", "owner-legacy"); got["termsAccepted"] != true {
		t.Fatalf("legacy shop after accepting: %v", got)
	}
	if got := resolve("X-Seller-ID", "legacy"); got["termsAccepted"] != true {
		t.Fatalf("legacy shop by ID after accepting: %v", got)
	}
}
