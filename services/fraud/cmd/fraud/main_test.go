package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEvaluateRisk(t *testing.T) {
	tests := []struct {
		name         string
		recentOrders int
		itemCount    int
		wantScore    int
		wantDecision string
		wantReasons  int
	}{
		{name: "ordinary order", recentOrders: 0, itemCount: 2, wantScore: 0, wantDecision: "ALLOW"},
		{name: "four recent orders stay below review threshold", recentOrders: 3, itemCount: 1, wantScore: 0, wantDecision: "ALLOW"},
		{name: "fifth order requires review", recentOrders: 4, itemCount: 1, wantScore: 60, wantDecision: "REVIEW", wantReasons: 1},
		{name: "large basket requires review", recentOrders: 0, itemCount: 10, wantScore: 40, wantDecision: "REVIEW", wantReasons: 1},
		{name: "combined signals require review", recentOrders: 4, itemCount: 10, wantScore: 100, wantDecision: "REVIEW", wantReasons: 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			score, reasons, decision := evaluateRisk(test.recentOrders, test.itemCount)
			if score != test.wantScore || decision != test.wantDecision || len(reasons) != test.wantReasons {
				t.Fatalf("evaluateRisk(%d, %d) = (%d, %v, %q); want (%d, %d reasons, %q)",
					test.recentOrders, test.itemCount, score, reasons, decision,
					test.wantScore, test.wantReasons, test.wantDecision)
			}
		})
	}
}

// Fraud cases are for administrators: every other role is refused before
// the database is touched.
func TestFraudEndpointsRequirePermission(t *testing.T) {
	a := &app{}
	for _, role := range []string{"SUPPORT_AGENT", "FINANCE_AGENT", "WAREHOUSE_AGENT", "CUSTOMER", ""} {
		for name, handler := range map[string]http.HandlerFunc{"list": a.listCases, "resolve": a.resolveCase} {
			request := httptest.NewRequest(http.MethodGet, "/v1/admin/fraud/cases", nil)
			if role != "" {
				request.Header.Set("X-Principal-Role", role)
			}
			response := httptest.NewRecorder()
			handler(response, request)
			want := http.StatusForbidden
			if role == "" {
				want = http.StatusUnauthorized // nobody signed in
			}
			if response.Code != want {
				t.Fatalf("%q %s: status %d; want %d", role, name, response.Code, want)
			}
		}
	}
}
