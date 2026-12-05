package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/dbx"
	"github.com/shopclass/commerce/platform/eventbus"
	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/ids"
	"github.com/shopclass/commerce/platform/migrate"
	"github.com/shopclass/commerce/platform/principal"
)

//go:embed migrations/*.sql
var migrations embed.FS

type cart struct {
	ID         string     `json:"id"`
	CustomerID string     `json:"customerId"`
	Currency   string     `json:"currency"`
	Lines      []cartLine `json:"lines"`
}

type cartLine struct {
	ProductID string `json:"productId"`
	Quantity  int    `json:"quantity"`
}

type cartCreateRequest struct {
	CustomerID string `json:"customerId"`
	Currency   string `json:"currency"`
}

type cartApp struct{ db *pgxpool.Pool }

func main() {
	httpx.RefuseDevelopmentSecrets()
	ctx, stop := httpx.NewSignalContext()
	defer stop()
	db := connect(ctx)
	defer db.Close()
	if err := migrate.Apply(ctx, db, migrations, "migrations"); err != nil {
		log.Fatal(err)
	}
	app := &cartApp{db: db}
	brokers := strings.Split(requiredEnv("KAFKA_BOOTSTRAP_SERVERS"), ",")
	go relay(ctx, db, brokers)
	go app.watchPrices(ctx, brokers)
	go app.remindAbandonedCarts(ctx)
	go app.watchPreferences(ctx, brokers)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", app.health)
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) { httpx.JSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /readyz", app.health)
	mux.HandleFunc("POST /v1/carts", app.create)
	mux.HandleFunc("GET /v1/carts/{id}", app.get)
	mux.HandleFunc("PUT /v1/carts/{id}/lines", app.upsertLine)
	mux.HandleFunc("PUT /v1/carts/saved", app.saveCart)
	mux.HandleFunc("GET /v1/wishlists", app.getWishlist)
	mux.HandleFunc("POST /v1/wishlists", app.addWishlistItems)
	mux.HandleFunc("PUT /v1/wishlists/{productId}", app.addWishlistItem)
	mux.HandleFunc("DELETE /v1/wishlists/{productId}", app.removeWishlistItem)
	slog.Info("cart listening", "address", ":8088")
	if err := httpx.Serve(ctx, httpx.NewServer(":8088", httpx.Correlation(principal.Protect(httpx.WithPoolAndOutboxMetrics(mux, os.Getenv("METRICS_TOKEN"), db))))); err != nil {
		log.Fatal(err)
	}
}

func requiredEnv(key string) string {
	value := os.Getenv(key)
	if value == "" {
		log.Fatalf("%s is required", key)
	}
	return value
}

func connect(ctx context.Context) *pgxpool.Pool {
	pool, err := dbx.NewPool(ctx, requiredEnv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	for deadline := time.Now().Add(45 * time.Second); time.Now().Before(deadline); time.Sleep(time.Second) {
		if dbx.Ping(ctx, pool) == nil {
			return pool
		}
	}
	pool.Close()
	log.Fatal("cart database is unavailable")
	return nil
}

func (a *cartApp) health(w http.ResponseWriter, r *http.Request) {
	if dbx.Ping(r.Context(), a.db) != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	httpx.JSON(w, 200, map[string]string{"status": "ok"})
}

func (a *cartApp) create(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, 401, "authenticated customer is required")
		return
	}
	var req cartCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Currency) != 3 {
		httpx.Error(w, 400, "ISO currency is required")
		return
	}
	if req.CustomerID != "" && req.CustomerID != customerID {
		httpx.Error(w, 403, "customer identity mismatch")
		return
	}
	req.Currency = strings.ToUpper(req.Currency)
	c := cart{ID: ids.New(), CustomerID: customerID, Currency: req.Currency, Lines: []cartLine{}}
	if _, err := a.db.Exec(r.Context(), "INSERT INTO carts(id,customer_id,currency) VALUES($1,$2,$3)", c.ID, c.CustomerID, c.Currency); err != nil {
		httpx.Error(w, 500, "could not create cart")
		return
	}
	httpx.JSON(w, 201, c)
}

func (a *cartApp) get(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, 401, "authenticated customer is required")
		return
	}
	var c cart
	if a.db.QueryRow(r.Context(), "SELECT id,customer_id,currency FROM carts WHERE id=$1 AND customer_id=$2", r.PathValue("id"), customerID).Scan(&c.ID, &c.CustomerID, &c.Currency) != nil {
		httpx.Error(w, 404, "cart not found")
		return
	}
	c.Lines = []cartLine{}
	rows, err := a.db.Query(r.Context(), "SELECT product_id,quantity FROM cart_lines WHERE cart_id=$1 ORDER BY product_id", c.ID)
	if err != nil {
		httpx.Error(w, 500, "could not read cart")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var line cartLine
		if rows.Scan(&line.ProductID, &line.Quantity) != nil {
			httpx.Error(w, 500, "could not decode cart")
			return
		}
		c.Lines = append(c.Lines, line)
	}
	httpx.JSON(w, 200, c)
}

func (a *cartApp) upsertLine(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, 401, "authenticated customer is required")
		return
	}
	cartID := r.PathValue("id")
	var line cartLine
	if err := json.NewDecoder(r.Body).Decode(&line); err != nil || line.ProductID == "" || line.Quantity < 1 {
		httpx.Error(w, 400, "productId and positive quantity are required")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	var customer, currency string
	if tx.QueryRow(r.Context(), "SELECT customer_id,currency FROM carts WHERE id=$1 AND customer_id=$2", cartID, customerID).Scan(&customer, &currency) != nil {
		httpx.Error(w, 404, "cart not found")
		return
	}
	if _, err = tx.Exec(r.Context(), "INSERT INTO cart_lines(cart_id,product_id,quantity) VALUES($1,$2,$3) ON CONFLICT (cart_id,product_id) DO UPDATE SET quantity=EXCLUDED.quantity", cartID, line.ProductID, line.Quantity); err != nil {
		httpx.Error(w, 500, "could not update cart")
		return
	}
	rows, err := tx.Query(r.Context(), "SELECT product_id,quantity FROM cart_lines WHERE cart_id=$1 ORDER BY product_id", cartID)
	if err != nil {
		httpx.Error(w, 500, "could not read cart")
		return
	}
	lines := []contracts.CartLineData{}
	for rows.Next() {
		var item contracts.CartLineData
		if rows.Scan(&item.ProductID, &item.Quantity) != nil {
			rows.Close()
			httpx.Error(w, 500, "could not decode cart")
			return
		}
		lines = append(lines, item)
	}
	rows.Close()
	event := contracts.NewEvent(r.Context(), contracts.CartUpdated, "cart", "cart", cartID, httpx.CorrelationID(r), "", contracts.CartUpdatedData{CartID: cartID, CustomerID: customer, Lines: lines, Currency: currency}, time.Now().UTC())
	payload, _ := json.Marshal(event)
	if _, err = tx.Exec(r.Context(), "INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)", event.ID, "commerce.cart.v1", event.Key, payload, event.OccurredAt); err != nil {
		httpx.Error(w, 500, "could not queue cart event")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "could not commit cart")
		return
	}
	httpx.JSON(w, 200, cart{ID: cartID, CustomerID: customer, Currency: currency, Lines: []cartLine{line}})
}

type wishlistResponse struct {
	ProductIDs []string `json:"productIds"`
}

type wishlistItemsRequest struct {
	ProductIDs []string `json:"productIds"`
}

const maxWishlistItems = 100

func wishlistCustomerID(r *http.Request) (string, bool) {
	customerID := strings.TrimSpace(r.Header.Get("X-Customer-ID"))
	return customerID, customerID != "" && !strings.HasPrefix(customerID, "guest-")
}

func normalizeWishlistProductIDs(productIDs []string) ([]string, bool) {
	if len(productIDs) > maxWishlistItems {
		return nil, false
	}
	normalized := make([]string, 0, len(productIDs))
	seen := make(map[string]struct{}, len(productIDs))
	for _, productID := range productIDs {
		productID = strings.TrimSpace(productID)
		if productID == "" || len(productID) > 160 {
			return nil, false
		}
		if _, exists := seen[productID]; exists {
			continue
		}
		seen[productID] = struct{}{}
		normalized = append(normalized, productID)
	}
	return normalized, true
}

func (a *cartApp) getWishlist(w http.ResponseWriter, r *http.Request) {
	customerID, ok := wishlistCustomerID(r)
	if !ok {
		httpx.Error(w, http.StatusUnauthorized, "authenticated customer is required")
		return
	}
	rows, err := a.db.Query(r.Context(), "SELECT product_id FROM wishlist_items WHERE customer_id=$1 ORDER BY created_at DESC,product_id", customerID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not read wishlist")
		return
	}
	defer rows.Close()
	productIDs := []string{}
	for rows.Next() {
		var productID string
		if err := rows.Scan(&productID); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not decode wishlist")
			return
		}
		productIDs = append(productIDs, productID)
	}
	if rows.Err() != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not read wishlist")
		return
	}
	httpx.JSON(w, http.StatusOK, wishlistResponse{ProductIDs: productIDs})
}

func (a *cartApp) addWishlistItems(w http.ResponseWriter, r *http.Request) {
	customerID, ok := wishlistCustomerID(r)
	if !ok {
		httpx.Error(w, http.StatusUnauthorized, "authenticated customer is required")
		return
	}
	var req wishlistItemsRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "valid product IDs are required")
		return
	}
	productIDs, ok := normalizeWishlistProductIDs(req.ProductIDs)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "wishlist accepts up to 100 valid product IDs")
		return
	}
	if err := a.insertWishlistItems(r.Context(), customerID, verifiedEmail(r.Header.Get("X-Customer-Email")), productIDs); err != nil {
		if err == errWishlistLimit {
			httpx.Error(w, http.StatusConflict, "wishlist can contain at most 100 products")
			return
		}
		httpx.Error(w, http.StatusInternalServerError, "could not update wishlist")
		return
	}
	httpx.JSON(w, http.StatusOK, wishlistResponse{ProductIDs: productIDs})
}

func (a *cartApp) addWishlistItem(w http.ResponseWriter, r *http.Request) {
	customerID, ok := wishlistCustomerID(r)
	if !ok {
		httpx.Error(w, http.StatusUnauthorized, "authenticated customer is required")
		return
	}
	productIDs, ok := normalizeWishlistProductIDs([]string{r.PathValue("productId")})
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "valid product ID is required")
		return
	}
	if err := a.insertWishlistItems(r.Context(), customerID, verifiedEmail(r.Header.Get("X-Customer-Email")), productIDs); err != nil {
		if err == errWishlistLimit {
			httpx.Error(w, http.StatusConflict, "wishlist can contain at most 100 products")
			return
		}
		httpx.Error(w, http.StatusInternalServerError, "could not update wishlist")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"productId": productIDs[0]})
}

var errWishlistLimit = errors.New("wishlist item limit reached")

// insertWishlistItems saves products for a customer. email (the verified
// address, or "") and the product's current price are what price-drop
// emails use; re-saving refreshes the email but keeps the reference price.
func (a *cartApp) insertWishlistItems(ctx context.Context, customerID, email string, productIDs []string) error {
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1)::bigint)", customerID); err != nil {
		return err
	}
	var existingCount int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM wishlist_items WHERE customer_id=$1", customerID).Scan(&existingCount); err != nil {
		return err
	}
	var newCount int
	for _, productID := range productIDs {
		var exists bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM wishlist_items WHERE customer_id=$1 AND product_id=$2)", customerID, productID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			newCount++
		}
	}
	if existingCount+newCount > maxWishlistItems {
		return errWishlistLimit
	}
	for _, productID := range productIDs {
		if _, err := tx.Exec(ctx, `INSERT INTO wishlist_items(customer_id,product_id,recipient_email,reference_price_minor,reference_currency)
			SELECT $1,$2,$3,p.price_minor,p.currency FROM (SELECT 1) AS one LEFT JOIN product_prices p ON p.product_id=$2
			ON CONFLICT (customer_id,product_id) DO UPDATE SET recipient_email=CASE
				WHEN EXCLUDED.recipient_email<>'' THEN EXCLUDED.recipient_email ELSE wishlist_items.recipient_email END`,
			customerID, productID, email); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (a *cartApp) removeWishlistItem(w http.ResponseWriter, r *http.Request) {
	customerID, ok := wishlistCustomerID(r)
	if !ok {
		httpx.Error(w, http.StatusUnauthorized, "authenticated customer is required")
		return
	}
	productIDs, ok := normalizeWishlistProductIDs([]string{r.PathValue("productId")})
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "valid product ID is required")
		return
	}
	if _, err := a.db.Exec(r.Context(), "DELETE FROM wishlist_items WHERE customer_id=$1 AND product_id=$2", customerID, productIDs[0]); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not update wishlist")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func relay(ctx context.Context, db *pgxpool.Pool, brokers []string) {
	eventbus.RunOutboxRelay(ctx, db, brokers)
}
