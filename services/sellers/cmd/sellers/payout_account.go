package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/iban"
)

// payoutAccountView is what the shop owner sees of the account their payouts
// go to: never the full IBAN.
type payoutAccountView struct {
	MaskedIBAN    string    `json:"maskedIban"`
	AccountHolder string    `json:"accountHolder"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// ownerShop returns the shop the signed-in user owns. Only the owner accepts
// the seller terms and decides where the shop's money goes.
func (a *app) ownerShop(w http.ResponseWriter, r *http.Request) (seller, bool) {
	user := callerID(r)
	if user == "" {
		httpx.Error(w, http.StatusUnauthorized, "sign in to manage your shop")
		return seller{}, false
	}
	var s seller
	err := a.db.QueryRow(r.Context(), `SELECT s.id,s.legal_name,s.store_name,s.status,s.contact_email FROM sellers s
		JOIN seller_users su ON su.seller_id=s.id WHERE su.user_id=$1 AND su.seller_role='OWNER'`, user).
		Scan(&s.ID, &s.LegalName, &s.StoreName, &s.Status, &s.ContactEmail)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusForbidden, "only the shop owner can do this")
		return seller{}, false
	}
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not load seller account")
		return seller{}, false
	}
	return s, true
}

func (a *app) getPayoutAccount(w http.ResponseWriter, r *http.Request) {
	s, ok := a.ownerShop(w, r)
	if !ok {
		return
	}
	var stored string
	var view payoutAccountView
	err := a.db.QueryRow(r.Context(), `SELECT iban,account_holder,updated_at FROM seller_payout_accounts WHERE seller_id=$1`, s.ID).
		Scan(&stored, &view.AccountHolder, &view.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "no payout account yet")
		return
	}
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not load payout account")
		return
	}
	view.MaskedIBAN = iban.Mask(stored)
	httpx.JSON(w, http.StatusOK, view)
}

// putPayoutAccount sets the account the shop is paid to and tells the shop
// by email (SellerPayoutAccountChanged), so an owner whose account was taken
// over learns of it before money moves. Saving the same account again
// changes nothing and sends nothing.
func (a *app) putPayoutAccount(w http.ResponseWriter, r *http.Request) {
	s, ok := a.ownerShop(w, r)
	if !ok {
		return
	}
	if s.Status == "SUSPENDED" {
		httpx.Error(w, http.StatusForbidden, "a suspended shop cannot change its payout account")
		return
	}
	var request struct {
		IBAN          string `json:"iban"`
		AccountHolder string `json:"accountHolder"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&request) != nil {
		httpx.Error(w, http.StatusBadRequest, "a valid IBAN and the account holder's name are required")
		return
	}
	normalized, holder := iban.Normalize(request.IBAN), strings.TrimSpace(request.AccountHolder)
	if !iban.Valid(normalized) {
		httpx.Error(w, http.StatusBadRequest, "a valid IBAN is required")
		return
	}
	if length := utf8.RuneCountInString(holder); length < 2 || length > 140 {
		httpx.Error(w, http.StatusBadRequest, "the account holder name is required")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	defer rollbackSellerTransaction(tx)
	view := payoutAccountView{MaskedIBAN: iban.Mask(normalized)}
	err = tx.QueryRow(r.Context(), `INSERT INTO seller_payout_accounts(seller_id,iban,account_holder,updated_by) VALUES($1,$2,$3,$4)
		ON CONFLICT (seller_id) DO UPDATE SET iban=EXCLUDED.iban,account_holder=EXCLUDED.account_holder,updated_at=now(),updated_by=EXCLUDED.updated_by
		WHERE seller_payout_accounts.iban<>EXCLUDED.iban OR seller_payout_accounts.account_holder<>EXCLUDED.account_holder
		RETURNING account_holder,updated_at`, s.ID, normalized, holder, callerID(r)).Scan(&view.AccountHolder, &view.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		// Unchanged: the same account was saved again.
		if err := tx.QueryRow(r.Context(), `SELECT account_holder,updated_at FROM seller_payout_accounts WHERE seller_id=$1`, s.ID).
			Scan(&view.AccountHolder, &view.UpdatedAt); err != nil {
			httpx.Error(w, http.StatusServiceUnavailable, "could not load payout account")
			return
		}
		httpx.JSON(w, http.StatusOK, view)
		return
	}
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not save payout account")
		return
	}
	event := contracts.NewEvent(r.Context(), contracts.SellerPayoutAccountChanged, "sellers", "seller", s.ID, httpx.CorrelationID(r), "",
		contracts.SellerPayoutAccountData{SellerID: s.ID, StoreName: s.StoreName, ContactEmail: s.ContactEmail, IBANLast4: iban.Last4(normalized)},
		time.Now().UTC())
	payload, err := json.Marshal(event)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not encode seller event")
		return
	}
	if _, err := tx.Exec(r.Context(), "INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)",
		event.ID, "marketplace.sellers.v1", event.Key, payload, event.OccurredAt); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not queue seller event")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not save payout account")
		return
	}
	httpx.JSON(w, http.StatusOK, view)
}
