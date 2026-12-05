package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"os"
	"strings"
	"time"
	_ "time/tzdata" // Europe/Belgrade for expiry dates, whatever the image has

	"github.com/jackc/pgx/v5"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/eventbus"
	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/ids"
)

// The first-order coupon every newly verified account receives: 5 € off an
// order of at least 30 €, for 30 days, once, and only for that account.
const (
	welcomeAmountMinor      = 500
	welcomeMinSubtotalMinor = 3000
	welcomeCurrency         = "EUR"
	welcomeValidity         = 30 * 24 * time.Hour
)

// errCouponOtherAccount: a personal coupon applied by someone else.
var errCouponOtherAccount = errors.New("this coupon belongs to another account")

const couponAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // no 0/O or 1/I to misread

func welcomeCode() (string, error) {
	code := make([]byte, 6)
	for i := range code {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(couponAlphabet))))
		if err != nil {
			return "", err
		}
		code[i] = couponAlphabet[n.Int64()]
	}
	return "MIRESEVINI-" + string(code), nil
}

func welcomeEmail(code string, endsAt time.Time, publicURL string) (string, string) {
	return "5 € zbritje për porosinë tënde të parë | Pantreg",
		fmt.Sprintf("Mirë se erdhe në Pantreg! Si falënderim që krijove llogarinë, ke 5 € zbritje në porosinë e parë prej 30 € e lart.\n\n"+
			"Kodi yt: %s\nVlen deri më %s, një herë, vetëm me llogarinë tënde. Shkruaje te \"Kodi i kuponit\" në hapin e pagesës.\n\n%s\n\n"+
			"Për të mos marrë më emaila me oferta, ndryshoje cilësimin te: %s/account#emailat",
			code, endsAt.In(kosovo()).Format("02.01.2006"), strings.TrimRight(publicURL, "/"), strings.TrimRight(publicURL, "/"))
}

func kosovo() *time.Location {
	if location, err := time.LoadLocation("Europe/Belgrade"); err == nil {
		return location
	}
	return time.UTC
}

// consumeIdentity issues the welcome coupon when an account is verified.
func consumeIdentity(ctx context.Context, app *pricingApp, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.identity.v1", "pricing-welcome-coupon-v1", func(ctx context.Context, raw []byte) error {
		var envelope struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(raw, &envelope) != nil {
			return eventbus.Permanent(fmt.Errorf("decode identity event envelope"))
		}
		if envelope.Type != contracts.CustomerVerified {
			return nil
		}
		var event contracts.Event[contracts.CustomerVerifiedData]
		if json.Unmarshal(raw, &event) != nil || event.Data.CustomerID == "" || event.Data.Email == "" {
			return eventbus.Permanent(fmt.Errorf("decode verified customer"))
		}
		return app.issueWelcomeCoupon(ctx, event.Data, time.Now().UTC())
	})
	if err != nil && ctx.Err() == nil {
		slog.Error("welcome coupon consumer stopped", "error", err)
	}
}

// issueWelcomeCoupon creates the account's coupon and emails it, once per
// account however often the event is delivered.
func (a *pricingApp) issueWelcomeCoupon(ctx context.Context, customer contracts.CustomerVerifiedData, now time.Time) error {
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", "welcome:"+customer.CustomerID); err != nil {
		return err
	}
	var existing string
	switch err := tx.QueryRow(ctx, "SELECT code FROM welcome_coupons WHERE customer_id=$1", customer.CustomerID).Scan(&existing); {
	case err == nil:
		return nil
	case !errors.Is(err, pgx.ErrNoRows):
		return err
	}
	code, err := welcomeCode()
	if err != nil {
		return err
	}
	endsAt := now.Add(welcomeValidity)
	if _, err := tx.Exec(ctx, `INSERT INTO coupons(code,amount_minor,currency,min_subtotal_minor,starts_at,ends_at,
		max_redemptions,max_per_customer,owner_customer_id,created_by)
		VALUES($1,$2,$3,$4,$5,$6,1,1,$7,'welcome')`,
		code, welcomeAmountMinor, welcomeCurrency, welcomeMinSubtotalMinor, now, endsAt, customer.CustomerID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO welcome_coupons(customer_id,code,created_at) VALUES($1,$2,$3)",
		customer.CustomerID, code, now); err != nil {
		return err
	}
	// The coupon is the account's either way (account page, checkout); it is
	// emailed only to accounts that agreed to offer emails.
	if !customer.OffersOptIn {
		return tx.Commit(ctx)
	}
	subject, body := welcomeEmail(code, endsAt, os.Getenv("APP_PUBLIC_URL"))
	event := contracts.NewEvent(ctx, contracts.EmailRequested, "pricing", "welcome-coupon", customer.CustomerID, ids.New(), "",
		contracts.EmailRequestedData{Recipient: customer.Email, Subject: subject, Body: body}, now)
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)",
		event.ID, "commerce.notifications.v1", event.Key, payload, event.OccurredAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type myCoupon struct {
	Code             string    `json:"code"`
	AmountMinor      int64     `json:"amountMinor"`
	Currency         string    `json:"currency"`
	MinSubtotalMinor int64     `json:"minSubtotalMinor"`
	EndsAt           time.Time `json:"endsAt"`
}

// myCoupons lists the signed-in customer's personal coupons that can still be
// used (not expired, not used, still active), for the account page.
func (a *pricingApp) myCoupons(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" || strings.HasPrefix(customerID, "guest-") {
		httpx.Error(w, http.StatusUnauthorized, "authenticated customer is required")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT c.code,c.amount_minor,COALESCE(c.currency,''),c.min_subtotal_minor,c.ends_at
		FROM coupons c
		WHERE c.owner_customer_id=$1 AND c.active AND c.ends_at > now()
		  AND (c.max_redemptions IS NULL OR c.redemptions < c.max_redemptions)
		  AND NOT EXISTS (SELECT 1 FROM coupon_redemptions r WHERE r.code=c.code AND r.customer_id=$1 AND r.released_at IS NULL)
		ORDER BY c.ends_at`, customerID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not read coupons")
		return
	}
	defer rows.Close()
	items := []myCoupon{}
	for rows.Next() {
		var item myCoupon
		if err := rows.Scan(&item.Code, &item.AmountMinor, &item.Currency, &item.MinSubtotalMinor, &item.EndsAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not read coupons")
			return
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not read coupons")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}
