package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/mail"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/eventbus"
	"github.com/shopclass/commerce/platform/ids"
)

// Price-drop emails: when a saved product is published at a price at least
// priceDropPercent below the price it was saved at, the customer is emailed
// once, and the new price becomes the reference, so another email needs a
// further drop. The reference never rises: a price that goes up and comes
// back down to where it was is not a drop.
const priceDropPercent = 10

// verifiedEmail is the gateway's verified address for the signed-in customer,
// or "" when it is missing or malformed.
func verifiedEmail(header string) string {
	email := strings.TrimSpace(header)
	if address, err := mail.ParseAddress(email); err != nil || address.Address != email {
		return ""
	}
	return email
}

// isPriceDrop reports whether price is at least priceDropPercent below reference.
func isPriceDrop(reference, price int64) bool {
	return reference > 0 && price*100 <= reference*(100-priceDropPercent)
}

// formatMoney writes 1299 EUR as "12,99 €", the way the storefront shows prices.
func formatMoney(minor int64, currency string) string {
	symbol := currency
	if currency == "EUR" {
		symbol = "€"
	}
	whole := fmt.Sprintf("%d", minor/100)
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "." + whole[i:]
	}
	return fmt.Sprintf("%s,%02d %s", whole, minor%100, symbol)
}

func priceDropEmail(productID, name string, oldMinor, newMinor int64, currency, publicURL string) (string, string) {
	base := strings.TrimRight(publicURL, "/")
	percent := (oldMinor - newMinor) * 100 / oldMinor
	subject := fmt.Sprintf("Çmimi ra: %s tani %s | Pantreg", name, formatMoney(newMinor, currency))
	body := fmt.Sprintf("%s, që e ke ruajtur në Pantreg, kushtonte %s dhe tani kushton %s (−%d%%).\n%s/products/%s\n\n"+
		"E more këtë email sepse e ruajte produktin. Nëse nuk do më njoftime për të, hiqe nga Të ruajturat: %s/account#te-ruajtura\n%s",
		name, formatMoney(oldMinor, currency), formatMoney(newMinor, currency), percent, base, url.PathEscape(productID), base,
		offerEmailsFooter(publicURL))
	return subject, body
}

// watchPrices follows catalog publications for the prices of saved products.
func (a *cartApp) watchPrices(ctx context.Context, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.catalog.v1", "cart-price-watch-v1", func(ctx context.Context, raw []byte) error {
		var envelope struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(raw, &envelope) != nil {
			return eventbus.Permanent(fmt.Errorf("decode catalog event envelope"))
		}
		if envelope.Type != contracts.ProductPublished {
			return nil
		}
		var event contracts.Event[contracts.ProductPublishedData]
		if json.Unmarshal(raw, &event) != nil || event.Data.ProductID == "" {
			return eventbus.Permanent(fmt.Errorf("decode published product"))
		}
		return a.applyPublishedPrice(ctx, event.Data, time.Now().UTC())
	})
	if err != nil && ctx.Err() == nil {
		slog.Error("price watch stopped", "error", err)
	}
}

// applyPublishedPrice records the price and emails the customers whose saved
// product has dropped enough, in one transaction with the outbox.
func (a *cartApp) applyPublishedPrice(ctx context.Context, product contracts.ProductPublishedData, now time.Time) error {
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `INSERT INTO product_prices(product_id,name,price_minor,currency,updated_at) VALUES($1,$2,$3,$4,$5)
		ON CONFLICT (product_id) DO UPDATE SET name=EXCLUDED.name,price_minor=EXCLUDED.price_minor,currency=EXCLUDED.currency,updated_at=EXCLUDED.updated_at`,
		product.ProductID, product.Name, product.PriceMinor, product.Currency, now); err != nil {
		return err
	}
	// Products saved before their price was known (or in another currency)
	// start from this price.
	if _, err := tx.Exec(ctx, `UPDATE wishlist_items SET reference_price_minor=$2,reference_currency=$3
		WHERE product_id=$1 AND (reference_price_minor IS NULL OR reference_currency IS DISTINCT FROM $3)`,
		product.ProductID, product.PriceMinor, product.Currency); err != nil {
		return err
	}
	// Only customers who agreed to offer emails; the others keep their reference.
	rows, err := tx.Query(ctx, `SELECT w.customer_id,w.recipient_email,w.reference_price_minor FROM wishlist_items w
		JOIN customer_preferences p ON p.customer_id=w.customer_id AND p.offers_opt_in
		WHERE w.product_id=$1 AND w.reference_currency=$3 AND w.recipient_email<>'' AND $2*100 <= w.reference_price_minor*$4
		FOR UPDATE OF w`, product.ProductID, product.PriceMinor, product.Currency, 100-priceDropPercent)
	if err != nil {
		return err
	}
	type watcher struct {
		customerID, email string
		reference         int64
	}
	watchers := []watcher{}
	for rows.Next() {
		var item watcher
		if err := rows.Scan(&item.customerID, &item.email, &item.reference); err != nil {
			rows.Close()
			return err
		}
		watchers = append(watchers, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, item := range watchers {
		if !isPriceDrop(item.reference, product.PriceMinor) {
			continue
		}
		subject, body := priceDropEmail(product.ProductID, product.Name, item.reference, product.PriceMinor,
			product.Currency, os.Getenv("APP_PUBLIC_URL"))
		if err := queueEmail(ctx, tx, product.ProductID, item.email, subject, body, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE wishlist_items SET reference_price_minor=$3 WHERE customer_id=$1 AND product_id=$2`,
			item.customerID, product.ProductID, product.PriceMinor); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// queueEmail writes an email request to the outbox for the notifications service.
func queueEmail(ctx context.Context, tx pgx.Tx, key, recipient, subject, body string, now time.Time) error {
	event := contracts.NewEvent(ctx, contracts.EmailRequested, "cart", "email", key, ids.New(), "",
		contracts.EmailRequestedData{Recipient: recipient, Subject: subject, Body: body}, now)
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)",
		event.ID, "commerce.notifications.v1", event.Key, payload, event.OccurredAt)
	return err
}
