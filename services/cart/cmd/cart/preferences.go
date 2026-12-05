package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/eventbus"
)

// offerEmailsSetting is where every offer email sends a customer to stop them.
const offerEmailsSetting = "/account#emailat"

// offerEmailsFooter tells the customer how to turn offer emails off.
func offerEmailsFooter(publicURL string) string {
	return "Për të mos marrë më emaila me oferta, ndryshoje cilësimin te: " + strings.TrimRight(publicURL, "/") + offerEmailsSetting
}

// watchPreferences keeps the latest offer-email consent of each customer.
func (a *cartApp) watchPreferences(ctx context.Context, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.identity.v1", "cart-preferences-v1", func(ctx context.Context, raw []byte) error {
		var envelope struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(raw, &envelope) != nil {
			return eventbus.Permanent(fmt.Errorf("decode identity event envelope"))
		}
		if envelope.Type != contracts.CustomerPreferencesChanged {
			return nil
		}
		var event contracts.Event[contracts.CustomerPreferencesChangedData]
		if json.Unmarshal(raw, &event) != nil || event.Data.CustomerID == "" || event.Data.ChangedAt.IsZero() {
			return eventbus.Permanent(fmt.Errorf("decode customer preferences"))
		}
		return a.applyPreferences(ctx, event.Data)
	})
	if err != nil && ctx.Err() == nil {
		slog.Error("preference watch stopped", "error", err)
	}
}

// applyPreferences stores a consent unless a newer one is already stored.
func (a *cartApp) applyPreferences(ctx context.Context, p contracts.CustomerPreferencesChangedData) error {
	_, err := a.db.Exec(ctx, `INSERT INTO customer_preferences(customer_id,offers_opt_in,changed_at) VALUES($1,$2,$3)
		ON CONFLICT (customer_id) DO UPDATE SET offers_opt_in=EXCLUDED.offers_opt_in,changed_at=EXCLUDED.changed_at
		WHERE customer_preferences.changed_at < EXCLUDED.changed_at`, p.CustomerID, p.OffersOptIn, p.ChangedAt)
	return err
}
