package main

import (
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/audit"
	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/staff"
)

type adminSellerPayoutAccount struct {
	IBAN          string    `json:"iban"`
	AccountHolder string    `json:"accountHolder"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// adminSeller is a shop as staff with sellers.read (finance and admins) see
// it, including the full account its payouts go to.
type adminSeller struct {
	ID              string                    `json:"id"`
	LegalName       string                    `json:"legalName"`
	StoreName       string                    `json:"storeName"`
	Status          string                    `json:"status"`
	ProfileImageURL string                    `json:"profileImageUrl,omitempty"`
	TaxNumber       string                    `json:"taxNumber"`
	BusinessAddress string                    `json:"businessAddress"`
	ContactEmail    string                    `json:"contactEmail"`
	TermsVersion    string                    `json:"termsVersion,omitempty"`
	TermsAcceptedAt *time.Time                `json:"termsAcceptedAt"`
	PayoutAccount   *adminSellerPayoutAccount `json:"payoutAccount"`
	CreatedAt       time.Time                 `json:"createdAt"`
	ApprovedAt      *time.Time                `json:"approvedAt,omitempty"`
}

const adminSellerQuery = `SELECT s.id,s.legal_name,s.store_name,s.status,COALESCE(s.profile_image_url,''),s.tax_number,s.business_address,
	s.contact_email,COALESCE(s.terms_version,''),s.terms_accepted_at,s.created_at,s.approved_at,p.iban,p.account_holder,p.updated_at
	FROM sellers s LEFT JOIN seller_payout_accounts p ON p.seller_id=s.id`

func scanAdminSeller(row interface{ Scan(...any) error }) (adminSeller, error) {
	var s adminSeller
	var account, holder *string
	var updated *time.Time
	err := row.Scan(&s.ID, &s.LegalName, &s.StoreName, &s.Status, &s.ProfileImageURL, &s.TaxNumber, &s.BusinessAddress,
		&s.ContactEmail, &s.TermsVersion, &s.TermsAcceptedAt, &s.CreatedAt, &s.ApprovedAt, &account, &holder, &updated)
	if err == nil && account != nil && holder != nil && updated != nil {
		s.PayoutAccount = &adminSellerPayoutAccount{IBAN: *account, AccountHolder: *holder, UpdatedAt: *updated}
	}
	return s, err
}

func (a *app) list(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.SellersRead) {
		return
	}
	rows, err := a.db.Query(r.Context(), adminSellerQuery+` ORDER BY s.created_at DESC,s.id`)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	defer rows.Close()
	sellers := []adminSeller{}
	for rows.Next() {
		s, err := scanAdminSeller(rows)
		if err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not decode seller")
			return
		}
		sellers = append(sellers, s)
	}
	if err := rows.Err(); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read seller applications")
		return
	}
	httpx.JSON(w, http.StatusOK, sellers)
}

func (a *app) adminSeller(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.SellersRead) {
		return
	}
	s, err := scanAdminSeller(a.db.QueryRow(r.Context(), adminSellerQuery+` WHERE s.id=$1`, r.PathValue("id")))
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "seller not found")
		return
	}
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	httpx.JSON(w, http.StatusOK, s)
}

func (a *app) approve(w http.ResponseWriter, r *http.Request) {
	a.moderate(w, r, "seller.approve", contracts.SellerApproved, "pending seller not found",
		`UPDATE sellers SET status='APPROVED',approved_at=now(),approved_by=$2 WHERE id=$1 AND status='PENDING'`, callerID(r))
}

func (a *app) suspend(w http.ResponseWriter, r *http.Request) {
	a.moderate(w, r, "seller.suspend", contracts.SellerSuspended, "approved seller not found",
		`UPDATE sellers SET status='SUSPENDED' WHERE id=$1 AND status='APPROVED'`)
}

// reinstate lifts a suspension; catalog restores the shop's listings on
// SellerReinstated.
func (a *app) reinstate(w http.ResponseWriter, r *http.Request) {
	a.moderate(w, r, "seller.reinstate", contracts.SellerReinstated, "suspended seller not found",
		`UPDATE sellers SET status='APPROVED' WHERE id=$1 AND status='SUSPENDED'`)
}

// moderate runs one status change (update takes the seller ID as $1, then
// extra), announces it and records who made it, in one transaction.
func (a *app) moderate(w http.ResponseWriter, r *http.Request, action, eventType, notFound, update string, extra ...any) {
	if !staff.Require(w, r, staff.SellersModerate) {
		return
	}
	id := r.PathValue("id")
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	defer rollbackSellerTransaction(tx)
	var s seller
	err = tx.QueryRow(r.Context(), update+` RETURNING id,legal_name,store_name,status,tax_number,business_address,contact_email`,
		append([]any{id}, extra...)...).Scan(&s.ID, &s.LegalName, &s.StoreName, &s.Status, &s.TaxNumber, &s.BusinessAddress, &s.ContactEmail)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, notFound)
		return
	}
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not update seller")
		return
	}
	if err = queue(r.Context(), tx, eventType, s, id, r.Header.Get("X-Correlation-ID")); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not queue seller event")
		return
	}
	if err = audit.Record(r.Context(), tx, r, "sellers", action, "seller", s.ID, ""); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not record the activity log")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not update seller")
		return
	}
	httpx.JSON(w, http.StatusOK, s)
}
