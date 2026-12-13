package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/shopclass/commerce/contracts"
)

// handleSellerEvent keeps the shop contact list current and tells a shop
// when the bank account its payouts go to changes.
func (a *app) handleSellerEvent(ctx context.Context, raw []byte) error {
	var envelope struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return err
	}
	switch envelope.Type {
	case contracts.SellerApproved:
		var event contracts.Event[contracts.SellerData]
		if err := json.Unmarshal(raw, &event); err != nil {
			return err
		}
		if event.Data.SellerID == "" || event.Data.ContactEmail == "" {
			return nil
		}
		_, err := a.db.Exec(ctx, `INSERT INTO seller_contacts(seller_id,store_name,contact_email) VALUES($1,$2,$3)
			ON CONFLICT(seller_id) DO UPDATE SET store_name=EXCLUDED.store_name,contact_email=EXCLUDED.contact_email`,
			event.Data.SellerID, event.Data.Name, event.Data.ContactEmail)
		return err
	case contracts.SellerPayoutAccountChanged:
		var event contracts.Event[contracts.SellerPayoutAccountData]
		if err := json.Unmarshal(raw, &event); err != nil {
			return err
		}
		return a.withEvent(ctx, event.ID, func(tx pgx.Tx) error {
			recipient := strings.TrimSpace(event.Data.ContactEmail)
			if recipient == "" {
				err := tx.QueryRow(ctx, `SELECT contact_email FROM seller_contacts WHERE seller_id=$1`, event.Data.SellerID).Scan(&recipient)
				if errors.Is(err, pgx.ErrNoRows) {
					return nil
				}
				if err != nil {
					return err
				}
			}
			subject, body := payoutAccountChangeEmail(event.Data)
			return enqueue(ctx, tx, "payout-account:"+event.ID, recipient, subject, body)
		})
	}
	return nil
}

// payoutAccountChangeEmail tells a shop that its payouts now go to another
// account, so an owner who did not make the change can stop it in time.
func payoutAccountChangeEmail(data contracts.SellerPayoutAccountData) (subject, body string) {
	contact := "na kontakto menjëherë"
	if email := supportEmail(); email != "" {
		contact = "na shkruaj menjëherë te " + email
	}
	return "Llogaria bankare e dyqanit u ndryshua | Pantreg",
		"Përshëndetje,\n\n" +
			"Llogaria bankare ku dyqani yt " + strings.TrimSpace(data.StoreName) + " merr pagesat nga Pantreg u ndryshua. " +
			"Pagesat e ardhshme do të dërgohen në llogarinë që mbaron me " + data.IBANLast4 + ".\n\n" +
			"Nëse nuk e bëre ti këtë ndryshim, " + contact + " që t'i ndalojmë pagesat.\n\n" +
			"Paneli i shitësit: " + strings.TrimRight(os.Getenv("APP_PUBLIC_URL"), "/") + "/seller"
}
