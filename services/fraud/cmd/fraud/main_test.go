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

func TestRequireAdmin(t *testing.T) {
	tests := []struct {
		role       string
		wantStatus int
		wantAccess bool
	}{
		{role: "ADMIN", wantAccess: true},
		{role: "SUPER_ADMIN", wantAccess: true},
		{role: "CUSTOMER", wantStatus: http.StatusForbidden},
		{role: "", wantStatus: http.StatusUnauthorized},
	}
	for _, test := range tests {
		t.Run(test.role, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/v1/admin/fraud/cases", nil)
			if test.role != "" {
				request.Header.Set("X-Principal-Role", test.role)
			}
			response := httptest.NewRecorder()
			got := requireAdmin(response, request)
			if got != test.wantAccess {
				t.Fatalf("requireAdmin() = %v; want %v", got, test.wantAccess)
			}
			if !test.wantAccess && response.Code != test.wantStatus {
				t.Fatalf("requireAdmin() status = %d; want %d", response.Code, test.wantStatus)
			}
		})
	}
}
