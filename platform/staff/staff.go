// Package staff is the one table of what each staff role may do. Services
// check it on every admin request; the storefront keeps a copy
// (web/app/admin/staff-permissions.json) only to decide which screens to show.
//
// The gateway signs a single role per request, the person's highest:
// SUPER_ADMIN > ADMIN > FINANCE_AGENT > SUPPORT_AGENT > WAREHOUSE_AGENT.
package staff

import (
	"net/http"
	"slices"

	"github.com/shopclass/commerce/platform/httpx"
)

// Permission names one kind of staff work.
type Permission string

const (
	Overview        Permission = "overview"
	OrdersRead      Permission = "orders.read"
	FraudDecide     Permission = "fraud.decide"
	ShipmentsRead   Permission = "shipments.read"
	ShipmentsMove   Permission = "shipments.move"
	ReturnsRead     Permission = "returns.read"
	ReturnsReview   Permission = "returns.review"
	ReturnsReceive  Permission = "returns.receive"
	RefundsManage   Permission = "refunds.manage"
	PayoutsManage   Permission = "payouts.manage"
	SellersRead     Permission = "sellers.read"
	SellersModerate Permission = "sellers.moderate"
	CatalogModerate Permission = "catalog.moderate"
	ReviewsModerate Permission = "reviews.moderate"
	StaffManage     Permission = "staff.manage"
	AuditRead       Permission = "audit.read"
)

var all = []Permission{
	Overview, OrdersRead, FraudDecide, ShipmentsRead, ShipmentsMove, ReturnsRead, ReturnsReview, ReturnsReceive,
	RefundsManage, PayoutsManage, SellersRead, SellersModerate, CatalogModerate, ReviewsModerate, StaffManage, AuditRead,
}

var table = map[string][]Permission{
	"SUPER_ADMIN": all,
	"ADMIN":       all,
	"SUPPORT_AGENT": {
		Overview, OrdersRead, ShipmentsRead, ReturnsRead, ReturnsReview, ReturnsReceive, ReviewsModerate,
	},
	"FINANCE_AGENT": {
		Overview, OrdersRead, ReturnsRead, RefundsManage, PayoutsManage, SellersRead,
	},
	"WAREHOUSE_AGENT": {
		Overview, ShipmentsRead, ShipmentsMove, ReturnsRead, ReturnsReceive,
	},
}

// Allowed reports whether a gateway-verified role may do p.
func Allowed(role string, p Permission) bool {
	return slices.Contains(table[role], p)
}

// IsStaff reports whether role is one of the staff roles.
func IsStaff(role string) bool {
	_, ok := table[role]
	return ok
}

// Require returns false, after answering 401 to a caller with no verified
// identity or 403 to one whose role may not do p.
func Require(w http.ResponseWriter, r *http.Request, p Permission) bool {
	role := r.Header.Get("X-Principal-Role")
	if Allowed(role, p) {
		return true
	}
	// No verified identity at all: ask the caller to sign in (401), so an
	// expired staff session leads back to sign-in rather than "no access".
	if role == "" && r.Header.Get("X-Customer-ID") == "" {
		httpx.Error(w, http.StatusUnauthorized, "sign in with a staff account")
		return false
	}
	httpx.Error(w, http.StatusForbidden, "your role cannot do this")
	return false
}

// Table returns a copy of the role-to-permissions table.
func Table() map[string][]Permission {
	copied := make(map[string][]Permission, len(table))
	for role, permissions := range table {
		copied[role] = slices.Clone(permissions)
	}
	return copied
}
