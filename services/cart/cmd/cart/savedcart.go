package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/shopclass/commerce/platform/httpx"
)

// Abandoned-cart reminder: a signed-in shopper's cart that has not changed for
// cartReminderDelay gets one email listing what is in it. The reminder is not
// repeated for the same cart; ordering or emptying the cart deletes it.
const (
	cartReminderDelay  = 4 * time.Hour
	maxSavedCartLines  = 50
	cartReminderBatch  = 50
	maxSavedCartNameLn = 200
)

type savedCartLine struct {
	ProductID string `json:"productId"`
	Name      string `json:"name"`
	Quantity  int    `json:"quantity"`
}

// normalizeSavedCart validates the lines the storefront sends. Names are the
// ones the shopper sees and only appear in the email to their own address.
func normalizeSavedCart(lines []savedCartLine) ([]savedCartLine, bool) {
	if len(lines) > maxSavedCartLines {
		return nil, false
	}
	out := make([]savedCartLine, 0, len(lines))
	seen := map[string]bool{}
	for _, line := range lines {
		line.ProductID = strings.TrimSpace(line.ProductID)
		line.Name = strings.Join(strings.Fields(line.Name), " ")
		if runes := []rune(line.Name); len(runes) > maxSavedCartNameLn {
			line.Name = string(runes[:maxSavedCartNameLn])
		}
		if line.ProductID == "" || len(line.ProductID) > 160 || line.Quantity < 1 || line.Quantity > 99 || seen[line.ProductID] {
			return nil, false
		}
		seen[line.ProductID] = true
		out = append(out, line)
	}
	return out, true
}

// saveCart stores (or, when empty, deletes) the signed-in customer's cart.
// Only a change of contents restarts the reminder clock.
func (a *cartApp) saveCart(w http.ResponseWriter, r *http.Request) {
	customerID, ok := wishlistCustomerID(r)
	if !ok {
		httpx.Error(w, http.StatusUnauthorized, "authenticated customer is required")
		return
	}
	var req struct {
		Lines []savedCartLine `json:"lines"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "valid cart lines are required")
		return
	}
	lines, ok := normalizeSavedCart(req.Lines)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "a cart holds up to 50 distinct products, 1–99 of each")
		return
	}
	email := verifiedEmail(r.Header.Get("X-Customer-Email"))
	if len(lines) == 0 || email == "" {
		if _, err := a.db.Exec(r.Context(), "DELETE FROM saved_carts WHERE customer_id=$1", customerID); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not save cart")
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	payload, err := json.Marshal(lines)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not save cart")
		return
	}
	if _, err := a.db.Exec(r.Context(), `INSERT INTO saved_carts(customer_id,recipient_email,lines,updated_at) VALUES($1,$2,$3,now())
		ON CONFLICT (customer_id) DO UPDATE SET recipient_email=EXCLUDED.recipient_email,lines=EXCLUDED.lines,
			updated_at=CASE WHEN saved_carts.lines IS DISTINCT FROM EXCLUDED.lines THEN now() ELSE saved_carts.updated_at END`,
		customerID, email, payload); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not save cart")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// cartReminderEmail lists the products, with current names and prices from
// the catalog where known, each linked so it opens on any device.
func cartReminderEmail(lines []savedCartLine, prices map[string]productPrice, publicURL string) (string, string) {
	base := strings.TrimRight(publicURL, "/")
	var list strings.Builder
	for _, line := range lines {
		name := line.Name
		price := ""
		if known, ok := prices[line.ProductID]; ok {
			name = known.Name
			price = " — " + formatMoney(known.PriceMinor*int64(line.Quantity), known.Currency)
		}
		if name == "" {
			name = "Produkt"
		}
		fmt.Fprintf(&list, "• %s × %d%s\n  %s/products/%s\n", name, line.Quantity, price, base, url.PathEscape(line.ProductID))
	}
	return "Produktet e tua po të presin në shportë | Pantreg",
		"Ke lënë këto produkte në shportë:\n\n" + list.String() +
			"\nVazhdo te pagesa: " + base + "/cart\nÇmimi dhe stoku konfirmohen në hapin e pagesës.\n\n" +
			"Kjo kujtesë dërgohet vetëm një herë. Nëse nuk do t'i blesh, mund ta zbrazësh shportën.\n" + offerEmailsFooter(publicURL)
}

type productPrice struct {
	Name       string
	PriceMinor int64
	Currency   string
}

// remindAbandonedCarts emails the carts that have been left long enough.
func (a *cartApp) remindAbandonedCarts(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if _, err := a.sendCartReminders(ctx, time.Now().UTC()); err != nil && ctx.Err() == nil {
			slog.Error("cart reminders failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (a *cartApp) sendCartReminders(ctx context.Context, now time.Time) (int, error) {
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	// Every due cart uses up its one reminder; only customers who agreed to
	// offer emails are sent it, so agreeing later never reminds about an old cart.
	rows, err := tx.Query(ctx, `SELECT c.customer_id,c.recipient_email,c.lines,COALESCE(p.offers_opt_in,FALSE) FROM saved_carts c
		LEFT JOIN customer_preferences p ON p.customer_id=c.customer_id
		WHERE c.reminded_at IS NULL AND c.updated_at <= $1
		ORDER BY c.updated_at FOR UPDATE OF c SKIP LOCKED LIMIT $2`, now.Add(-cartReminderDelay), cartReminderBatch)
	if err != nil {
		return 0, err
	}
	type due struct {
		customerID, email string
		lines             []savedCartLine
		optedIn           bool
	}
	carts := []due{}
	for rows.Next() {
		var item due
		var raw []byte
		if err := rows.Scan(&item.customerID, &item.email, &raw, &item.optedIn); err != nil {
			rows.Close()
			return 0, err
		}
		if json.Unmarshal(raw, &item.lines) != nil || len(item.lines) == 0 {
			item.optedIn = false
		}
		carts = append(carts, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	sent := 0
	for _, cart := range carts {
		if !cart.optedIn {
			if _, err := tx.Exec(ctx, "UPDATE saved_carts SET reminded_at=$2 WHERE customer_id=$1", cart.customerID, now); err != nil {
				return 0, err
			}
			continue
		}
		sent++
		ids := make([]string, len(cart.lines))
		for i, line := range cart.lines {
			ids[i] = line.ProductID
		}
		prices := map[string]productPrice{}
		priceRows, err := tx.Query(ctx, "SELECT product_id,name,price_minor,currency FROM product_prices WHERE product_id = ANY($1)", ids)
		if err != nil {
			return 0, err
		}
		for priceRows.Next() {
			var id string
			var price productPrice
			if err := priceRows.Scan(&id, &price.Name, &price.PriceMinor, &price.Currency); err != nil {
				priceRows.Close()
				return 0, err
			}
			prices[id] = price
		}
		priceRows.Close()
		subject, body := cartReminderEmail(cart.lines, prices, os.Getenv("APP_PUBLIC_URL"))
		if err := queueEmail(ctx, tx, cart.customerID, cart.email, subject, body, now); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx, "UPDATE saved_carts SET reminded_at=$2 WHERE customer_id=$1", cart.customerID, now); err != nil {
			return 0, err
		}
	}
	return sent, tx.Commit(ctx)
}
