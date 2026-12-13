//go:build integration

package main

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shopclass/commerce/platform/testdb"
)

// Every staff role, not only administrators, must sign in with two-factor
// authentication before it acts as staff.
func TestStaffRolesNeedTwoFactorSignIn(t *testing.T) {
	t.Setenv("IDENTITY_REQUIRE_ADMIN_MFA", "true")
	a := &app{db: testdb.New(t, migrations, "migrations"), gatewaySecret: "gateway-secret"}
	ctx := t.Context()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := a.db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}

	for i, role := range []string{"FINANCE_AGENT", "SUPPORT_AGENT", "WAREHOUSE_AGENT", "ADMIN"} {
		userID, token := "staff-"+role, "token-"+role
		exec("INSERT INTO users(id,email,display_name,password_hash,verified_at) VALUES($1,$2,'Staff','x',now())",
			userID, role+"@example.com")
		exec("INSERT INTO user_roles(user_id,role_name) VALUES($1,$2)", userID, role)
		sum := sha256.Sum256([]byte(token))
		exec("INSERT INTO sessions(id,user_id,token_hash,expires_at) VALUES($1,$2,$3,now()+interval '1 hour')",
			"session-"+string(rune('a'+i)), userID, sum[:])

		principal := func() string {
			t.Helper()
			request := httptest.NewRequest(http.MethodGet, "/v1/auth/introspect", nil)
			request.Header.Set("X-Gateway-Auth", "gateway-secret")
			request.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
			recorder := httptest.NewRecorder()
			a.introspect(recorder, request)
			var body introspectResponseForTest
			if recorder.Code != http.StatusOK || json.Unmarshal(recorder.Body.Bytes(), &body) != nil {
				t.Fatalf("%s: introspect %d %s", role, recorder.Code, recorder.Body)
			}
			return body.PrincipalRole
		}
		mfaRequired := func() bool {
			t.Helper()
			request := httptest.NewRequest(http.MethodGet, "/v1/auth/me", nil)
			request.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
			recorder := httptest.NewRecorder()
			a.me(recorder, request)
			var body struct {
				MFARequired bool `json:"mfaRequired"`
			}
			if recorder.Code != http.StatusOK || json.Unmarshal(recorder.Body.Bytes(), &body) != nil {
				t.Fatalf("%s: me %d %s", role, recorder.Code, recorder.Body)
			}
			return body.MFARequired
		}

		if got := principal(); got != "CUSTOMER" {
			t.Errorf("%s without two-factor: principal %s, want CUSTOMER", role, got)
		}
		if !mfaRequired() {
			t.Errorf("%s without two-factor: /me must ask for enrolment", role)
		}

		exec("UPDATE users SET mfa_secret_sealed='sealed' WHERE id=$1", userID)
		if got := principal(); got != role {
			t.Errorf("%s with two-factor: principal %s, want %s", role, got, role)
		}
		if mfaRequired() {
			t.Errorf("%s with two-factor: /me must not ask for enrolment", role)
		}
	}
}

type introspectResponseForTest struct {
	PrincipalRole string `json:"principalRole"`
}
