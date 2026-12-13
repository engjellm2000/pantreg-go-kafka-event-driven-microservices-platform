package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClassifyOrderQuery(t *testing.T) {
	full := "0123456789abcdef0123456789abcdef"
	for _, tc := range []struct {
		q, kind, value string
		ok             bool
	}{
		{"", "", "", true},
		{"   ", "", "", true},
		{"#ABCD1234", "prefix", "abcd1234", true},
		{"abcd1234", "prefix", "abcd1234", true},
		{" #" + "0123456789ABCDEF0123456789ABCDEF ", "id", full, true},
		{"Ana@Example.com", "email", "ana@example.com", true},
		{"+383 44 123 456", "phone", "44123456", true},
		{"044-123-456", "phone", "44123456", true},
		{"(044) 123 456", "phone", "44123456", true},
		{"12345", "", "", false},
		{"hello", "", "", false},
		{"#ABCD12345", "", "", false},
	} {
		kind, value, ok := classifyOrderQuery(tc.q)
		if kind != tc.kind || value != tc.value || ok != tc.ok {
			t.Errorf("classifyOrderQuery(%q) = (%q, %q, %v), want (%q, %q, %v)", tc.q, kind, value, ok, tc.kind, tc.value, tc.ok)
		}
	}
}

func TestAdminOrdersRequirePermission(t *testing.T) {
	a := &app{}
	for _, role := range []string{"WAREHOUSE_AGENT", "CUSTOMER", "SELLER", ""} {
		for name, handler := range map[string]http.HandlerFunc{
			"list": a.adminOrders, "detail": a.adminOrder, "summary": a.adminOrderSummary,
		} {
			request := httptest.NewRequest(http.MethodGet, "/v1/admin/orders", nil)
			request.SetPathValue("id", "o1")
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
}
