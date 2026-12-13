package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidProfileImageURL(t *testing.T) {
	for _, test := range []struct {
		name string
		url  string
		ok   bool
	}{
		{name: "empty", url: "", ok: true},
		{name: "https image", url: "https://images.example.com/store.jpg", ok: true},
		{name: "http image", url: "http://images.example.com/store.jpg"},
		{name: "credentials", url: "https://user:pass@images.example.com/store.jpg"},
		{name: "missing host", url: "https:///store.jpg"},
		{name: "oversized", url: "https://example.com/" + strings.Repeat("a", 2048)},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := validProfileImageURL(test.url); got != test.ok {
				t.Fatalf("validProfileImageURL(%q) = %t, want %t", test.url, got, test.ok)
			}
		})
	}
}

// Staff without the permission are refused before anything is read.
func TestAdminSellerEndpointsRequirePermission(t *testing.T) {
	a := &app{}
	check := func(role string, handlers map[string]http.HandlerFunc) {
		t.Helper()
		for name, handler := range handlers {
			request := httptest.NewRequest(http.MethodPost, "/v1/admin/sellers/s1", nil)
			request.SetPathValue("id", "s1")
			request.Header.Set("X-Principal-Role", role)
			recorder := httptest.NewRecorder()
			handler(recorder, request)
			want := http.StatusForbidden
			if role == "" {
				want = http.StatusUnauthorized // nobody signed in
			}
			if recorder.Code != want {
				t.Errorf("%s as %q: status %d, want %d", name, role, recorder.Code, want)
			}
		}
	}
	moderation := map[string]http.HandlerFunc{"approve": a.approve, "suspend": a.suspend, "reinstate": a.reinstate}
	for _, role := range []string{"", "CUSTOMER", "SELLER", "SUPPORT_AGENT", "WAREHOUSE_AGENT"} {
		check(role, moderation)
		check(role, map[string]http.HandlerFunc{"list": a.list, "detail": a.adminSeller})
	}
	// Finance reads sellers to pay them but cannot moderate them.
	check("FINANCE_AGENT", moderation)
}
