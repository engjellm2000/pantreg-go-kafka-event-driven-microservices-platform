package staff

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
)

// spec is the permission table from the launch-readiness design (section
// 2.1), written out cell by cell.
var spec = map[Permission][]string{
	Overview:        {"SUPER_ADMIN", "ADMIN", "SUPPORT_AGENT", "FINANCE_AGENT", "WAREHOUSE_AGENT"},
	OrdersRead:      {"SUPER_ADMIN", "ADMIN", "SUPPORT_AGENT", "FINANCE_AGENT"},
	FraudDecide:     {"SUPER_ADMIN", "ADMIN"},
	ShipmentsRead:   {"SUPER_ADMIN", "ADMIN", "SUPPORT_AGENT", "WAREHOUSE_AGENT"},
	ShipmentsMove:   {"SUPER_ADMIN", "ADMIN", "WAREHOUSE_AGENT"},
	ReturnsRead:     {"SUPER_ADMIN", "ADMIN", "SUPPORT_AGENT", "FINANCE_AGENT", "WAREHOUSE_AGENT"},
	ReturnsReview:   {"SUPER_ADMIN", "ADMIN", "SUPPORT_AGENT"},
	ReturnsReceive:  {"SUPER_ADMIN", "ADMIN", "SUPPORT_AGENT", "WAREHOUSE_AGENT"},
	RefundsManage:   {"SUPER_ADMIN", "ADMIN", "FINANCE_AGENT"},
	PayoutsManage:   {"SUPER_ADMIN", "ADMIN", "FINANCE_AGENT"},
	SellersRead:     {"SUPER_ADMIN", "ADMIN", "FINANCE_AGENT"},
	SellersModerate: {"SUPER_ADMIN", "ADMIN"},
	CatalogModerate: {"SUPER_ADMIN", "ADMIN"},
	ReviewsModerate: {"SUPER_ADMIN", "ADMIN", "SUPPORT_AGENT"},
	StaffManage:     {"SUPER_ADMIN", "ADMIN"},
	AuditRead:       {"SUPER_ADMIN", "ADMIN"},
}

var everyRole = []string{"SUPER_ADMIN", "ADMIN", "SUPPORT_AGENT", "FINANCE_AGENT", "WAREHOUSE_AGENT", "CUSTOMER", "SELLER", "", "admin"}

func TestAllowedMatchesSpec(t *testing.T) {
	if len(spec) != 16 {
		t.Fatalf("spec lists %d permissions, want 16", len(spec))
	}
	for permission, roles := range spec {
		for _, role := range everyRole {
			want := slices.Contains(roles, role)
			if got := Allowed(role, permission); got != want {
				t.Errorf("Allowed(%q, %q) = %v, want %v", role, permission, got, want)
			}
		}
	}
	if Allowed("ADMIN", Permission("unknown")) {
		t.Error("an unknown permission must be refused")
	}
}

func TestIsStaff(t *testing.T) {
	for _, role := range []string{"SUPER_ADMIN", "ADMIN", "SUPPORT_AGENT", "FINANCE_AGENT", "WAREHOUSE_AGENT"} {
		if !IsStaff(role) {
			t.Errorf("IsStaff(%q) = false", role)
		}
	}
	for _, role := range []string{"CUSTOMER", "SELLER", "", "admin"} {
		if IsStaff(role) {
			t.Errorf("IsStaff(%q) = true", role)
		}
	}
}

func TestRequireWrites403(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/v1/admin/payouts", nil)
	request.Header.Set("X-Principal-Role", "SUPPORT_AGENT")
	recorder := httptest.NewRecorder()
	if Require(recorder, request, PayoutsManage) {
		t.Fatal("support must not manage payouts")
	}
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", recorder.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil || body["error"] != "your role cannot do this" {
		t.Fatalf("body = %s", recorder.Body.String())
	}

	request.Header.Set("X-Principal-Role", "FINANCE_AGENT")
	recorder = httptest.NewRecorder()
	if !Require(recorder, request, PayoutsManage) || recorder.Body.Len() != 0 {
		t.Fatal("finance must manage payouts without a response being written")
	}
}

// The storefront mirrors the table to decide which sections to show.
// A caller with no verified identity is asked to sign in (401), not told its
// role is too low (403): a staff member whose session expired must not read
// "your role cannot do this".
func TestRequireAsksAnonymousCallersToSignIn(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/v1/admin/fraud/cases", nil)
	recorder := httptest.NewRecorder()
	if Require(recorder, request, FraudDecide) {
		t.Fatal("an anonymous caller must not decide fraud cases")
	}
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous: status = %d, want 401", recorder.Code)
	}

	request.Header.Set("X-Customer-ID", "customer-1")
	request.Header.Set("X-Principal-Role", "CUSTOMER")
	recorder = httptest.NewRecorder()
	if Require(recorder, request, FraudDecide) || recorder.Code != http.StatusForbidden {
		t.Fatalf("signed-in customer: status = %d, want 403", recorder.Code)
	}
}

func TestStorefrontMirrorMatches(t *testing.T) {
	raw, err := os.ReadFile("../../web/app/admin/staff-permissions.json")
	if err != nil {
		t.Fatal(err)
	}
	var mirror map[string][]Permission
	if err := json.Unmarshal(raw, &mirror); err != nil {
		t.Fatal(err)
	}
	table := Table()
	if len(mirror) != len(table) {
		t.Fatalf("mirror has %d roles, table has %d", len(mirror), len(table))
	}
	for role, permissions := range table {
		got := slices.Clone(mirror[role])
		want := slices.Clone(permissions)
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s: storefront %v, services %v", role, got, want)
		}
	}
}
