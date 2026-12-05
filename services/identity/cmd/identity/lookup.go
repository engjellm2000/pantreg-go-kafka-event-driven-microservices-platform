package main

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/shopclass/commerce/platform/httpx"
)

// Sign-in kinds the storefront's email-first form can continue with.
const (
	lookupNone     = "none"     // no account: show the short sign-up form
	lookupPassword = "password" // an account with a password: ask for it
	lookupOAuth    = "oauth"    // created through a provider, no password yet
)

type lookupResponse struct {
	Account   string   `json:"account"`
	Providers []string `json:"providers,omitempty"`
}

// lookup tells the email-first form which step comes next. It says whether
// an address has an account, which registration already reveals ("email
// already registered"), so it adds no new way to learn that; the gateway
// limits it with the other sign-in calls.
func (a *app) lookup(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Email string `json:"email"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&q) != nil {
		httpx.Error(w, 400, "Shkruaj një adresë emaili të vlefshme.")
		return
	}
	email, err := normalizedEmail(q.Email)
	if err != nil {
		httpx.Error(w, 400, "Shkruaj një adresë emaili të vlefshme.")
		return
	}
	var id string
	var passwordSet bool
	err = a.db.QueryRow(r.Context(),
		"SELECT id,password_set FROM users WHERE email=$1 AND deleted_at IS NULL", email).Scan(&id, &passwordSet)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.JSON(w, 200, lookupResponse{Account: lookupNone})
		return
	}
	if err != nil {
		httpx.Error(w, 500, "could not look up account")
		return
	}
	if passwordSet {
		httpx.JSON(w, 200, lookupResponse{Account: lookupPassword})
		return
	}
	rows, err := a.db.Query(r.Context(), "SELECT DISTINCT provider FROM oauth_identities WHERE user_id=$1 ORDER BY provider", id)
	if err != nil {
		httpx.Error(w, 500, "could not look up account")
		return
	}
	providers, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		httpx.Error(w, 500, "could not look up account")
		return
	}
	if len(providers) == 0 {
		// No password and no provider: only a password reset gets in.
		httpx.JSON(w, 200, lookupResponse{Account: lookupPassword})
		return
	}
	httpx.JSON(w, 200, lookupResponse{Account: lookupOAuth, Providers: providers})
}
