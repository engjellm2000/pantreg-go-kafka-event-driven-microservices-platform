//go:build integration

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shopclass/commerce/platform/testdb"
)

func TestLookupSaysWhichSignInStepComesNext(t *testing.T) {
	a := &app{db: testdb.New(t, migrations, "migrations")}
	ctx := t.Context()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := a.db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO users(id,email,display_name,password_hash,verified_at) VALUES('u1','ana@example.com','Ana','x',now())")
	exec("INSERT INTO users(id,email,display_name,password_hash,verified_at,password_set) VALUES('u2','gent@example.com','Gent','x',now(),FALSE)")
	exec("INSERT INTO oauth_identities(provider,subject,user_id) VALUES('google','g-1','u2')")
	exec("INSERT INTO users(id,email,display_name,password_hash,verified_at,deleted_at) VALUES('u3','gone@example.com','Gone','x',now(),now())")

	for _, tc := range []struct {
		email, want, providers string
		status                 int
	}{
		{email: "ana@example.com", want: lookupPassword, status: 200},
		{email: "gent@example.com", want: lookupOAuth, providers: "google", status: 200},
		{email: "new@example.com", want: lookupNone, status: 200},
		{email: "gone@example.com", want: lookupNone, status: 200},
		{email: "not an email", status: 400},
	} {
		rec := httptest.NewRecorder()
		body, _ := json.Marshal(map[string]string{"email": tc.email})
		a.lookup(rec, httptest.NewRequest(http.MethodPost, "/v1/auth/lookup", strings.NewReader(string(body))))
		if rec.Code != tc.status {
			t.Fatalf("%s: status %d, want %d (%s)", tc.email, rec.Code, tc.status, rec.Body)
		}
		if tc.status != 200 {
			continue
		}
		var got lookupResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if got.Account != tc.want || strings.Join(got.Providers, ",") != tc.providers {
			t.Errorf("%s: got %+v, want %s %q", tc.email, got, tc.want, tc.providers)
		}
	}
}
