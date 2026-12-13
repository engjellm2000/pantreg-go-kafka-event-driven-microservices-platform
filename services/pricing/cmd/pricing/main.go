package main

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/audit"
	"github.com/shopclass/commerce/platform/dbx"
	"github.com/shopclass/commerce/platform/eventbus"
	"github.com/shopclass/commerce/platform/grpcx"
	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/ids"
	"github.com/shopclass/commerce/platform/migrate"
	"github.com/shopclass/commerce/platform/pricingrpc"
	"github.com/shopclass/commerce/platform/principal"
	"github.com/shopclass/commerce/platform/staff"
)

//go:embed migrations/*.sql
var migrations embed.FS

type priceRequest struct {
	ProductID  string `json:"productId"`
	Currency   string `json:"currency"`
	PriceMinor int64  `json:"priceMinor"`
}

type quoteRequest struct {
	QuoteID        string             `json:"quoteId"`
	CartID         string             `json:"cartId"`
	CustomerID     string             `json:"customerId"`
	IdempotencyKey string             `json:"idempotencyKey"`
	Currency       string             `json:"currency"`
	CouponCode     string             `json:"couponCode"`
	Lines          []quoteRequestLine `json:"lines"`
}

type quoteRequestLine struct {
	ProductID string `json:"productId"`
	Quantity  int    `json:"quantity"`
}

type quoteLine struct {
	ProductID    string `json:"productId"`
	Name         string `json:"name,omitempty"`
	Quantity     int    `json:"quantity"`
	UnitMinor    int64  `json:"unitMinor"`
	LineMinor    int64  `json:"lineMinor"`
	MerchantID   string `json:"merchantId,omitempty"`
	MerchantName string `json:"merchantName,omitempty"`
	MerchantType string `json:"merchantType,omitempty"`
	// VATRateBps is the VAT rate contained in the (VAT-inclusive) price;
	// VATMinor the VAT of this line after its share of any discount.
	VATRateBps    int64 `json:"vatRateBps"`
	VATMinor      int64 `json:"vatMinor"`
	DiscountMinor int64 `json:"discountMinor,omitempty"`
}

type priceRecord struct {
	Name         string
	UnitMinor    int64
	MerchantID   string
	MerchantName string
	MerchantType string
	VATRateBps   int64
}

type quote struct {
	ID         string      `json:"id"`
	CartID     string      `json:"cartId"`
	CustomerID string      `json:"customerId"`
	Currency   string      `json:"currency"`
	TotalMinor int64       `json:"totalMinor"`
	Status     string      `json:"status"`
	Lines      []quoteLine `json:"lines"`
	ExpiresAt  time.Time   `json:"expiresAt"`
	CouponCode string      `json:"couponCode,omitempty"`
	totals
}

const quoteColumns = "id,cart_id,customer_id,currency,total_minor,status,lines,expires_at,COALESCE(coupon_code,''),breakdown"

type rowScanner interface{ Scan(dest ...any) error }

// scanQuote reads a quote row selected with quoteColumns.
func scanQuote(row rowScanner) (quote, error) {
	var q quote
	var rawLines, breakdown []byte
	if err := row.Scan(&q.ID, &q.CartID, &q.CustomerID, &q.Currency, &q.TotalMinor, &q.Status, &rawLines, &q.ExpiresAt,
		&q.CouponCode, &breakdown); err != nil {
		return quote{}, err
	}
	if err := json.Unmarshal(rawLines, &q.Lines); err != nil {
		return quote{}, err
	}
	if len(breakdown) > 0 {
		if err := json.Unmarshal(breakdown, &q.totals); err != nil {
			return quote{}, err
		}
	} else {
		// Quotes created before VAT/shipping: merchandise only.
		q.SubtotalMinor = q.TotalMinor
		q.Shipping = []shippingLine{}
	}
	q.totals.TotalMinor = q.TotalMinor
	return q, nil
}

type pricingApp struct {
	db *pgxpool.Pool
}

func main() {
	httpx.RefuseDevelopmentSecrets()
	ctx, stop := httpx.NewSignalContext()
	defer stop()
	db := connect(ctx)
	defer db.Close()
	if err := migrate.Apply(ctx, db, migrations, "migrations"); err != nil {
		log.Fatal(err)
	}
	app := &pricingApp{db: db}
	go func() {
		if err := grpcx.ListenAndServe(ctx, envOr("PRICING_GRPC_ADDR", ":9089"), func(server *grpc.Server) { pricingrpc.RegisterServer(server, app) }); err != nil {
			log.Printf("pricing grpc stopped: %v", err)
		}
	}()
	go relay(ctx, db, strings.Split(requiredEnv("KAFKA_BOOTSTRAP_SERVERS"), ","))
	go consumeCatalog(ctx, app, strings.Split(requiredEnv("KAFKA_BOOTSTRAP_SERVERS"), ","))
	go consumeOrders(ctx, app, strings.Split(requiredEnv("KAFKA_BOOTSTRAP_SERVERS"), ","))
	go consumeIdentity(ctx, app, strings.Split(requiredEnv("KAFKA_BOOTSTRAP_SERVERS"), ","))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", app.health)
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) { httpx.JSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /readyz", app.health)
	mux.HandleFunc("POST /v1/prices", app.setPrice)
	mux.HandleFunc("POST /v1/quotes", app.createQuote)
	mux.HandleFunc("GET /v1/quotes/{id}", app.getQuote)
	mux.HandleFunc("POST /v1/quotes/{id}/use", app.useQuote)
	mux.HandleFunc("GET /v1/coupons/mine", app.myCoupons)
	mux.HandleFunc("POST /v1/admin/coupons", app.createCoupon)
	mux.HandleFunc("GET /v1/admin/coupons", app.listCoupons)
	mux.HandleFunc("POST /v1/admin/coupons/{code}/deactivate", app.deactivateCoupon)
	slog.Info("pricing listening", "address", ":8089")
	if err := httpx.Serve(ctx, httpx.NewServer(":8089", httpx.Correlation(principal.Protect(httpx.WithPoolAndOutboxMetrics(mux, os.Getenv("METRICS_TOKEN"), db))))); err != nil {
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

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func (a *pricingApp) UseQuote(ctx context.Context, request *pricingrpc.UseQuoteRequest) (*pricingrpc.UseQuoteResponse, error) {
	if request == nil || request.QuoteID == "" || request.CustomerID == "" {
		return nil, fmt.Errorf("quote ID and customer ID are required")
	}
	if message := a.consumeQuote(ctx, request.QuoteID, request.CustomerID); message != "" {
		return nil, useQuoteError(message)
	}
	return &pricingrpc.UseQuoteResponse{Status: "USED"}, nil
}

// useQuoteError gives consumeQuote failures gRPC codes, so callers can tell a
// quote that can never be used (retrying is pointless) from a pricing outage
// (retrying may succeed).
func useQuoteError(message string) error {
	switch message {
	case "pricing database unavailable", "quote could not be consumed":
		return status.Error(codes.Unavailable, message)
	case "quote not found":
		return status.Error(codes.NotFound, message)
	default:
		return status.Error(codes.FailedPrecondition, message)
	}
}

// consumeQuote marks an active quote USED and redeems its coupon in one
// transaction. It returns a client-facing message on failure.
func (a *pricingApp) consumeQuote(ctx context.Context, quoteID, customerID string) string {
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return "pricing database unavailable"
	}
	defer tx.Rollback(ctx)
	var status, couponCode string
	var expires time.Time
	if err := tx.QueryRow(ctx, "SELECT status,expires_at,COALESCE(coupon_code,'') FROM quotes WHERE id=$1 AND customer_id=$2 FOR UPDATE",
		quoteID, customerID).Scan(&status, &expires, &couponCode); err != nil {
		return "quote not found"
	}
	if status != "ACTIVE" || !time.Now().UTC().Before(expires) {
		if status == "ACTIVE" {
			_, _ = tx.Exec(ctx, "UPDATE quotes SET status='EXPIRED' WHERE id=$1", quoteID)
			_ = tx.Commit(ctx)
		}
		return "quote is not active"
	}
	if couponCode != "" {
		// The UPDATE locks the coupon row, so concurrent redemptions of one
		// code are serialized and the per-customer count below is exact.
		var maxPerCustomer *int64
		err := tx.QueryRow(ctx, `UPDATE coupons SET redemptions=redemptions+1
			WHERE code=$1 AND active AND (max_redemptions IS NULL OR redemptions<max_redemptions)
			AND (ends_at IS NULL OR ends_at>now())
			RETURNING max_per_customer`, couponCode).Scan(&maxPerCustomer)
		if err != nil {
			return "coupon is no longer available; request a new quote"
		}
		if maxPerCustomer != nil {
			var standing int64
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM coupon_redemptions
				WHERE code=$1 AND customer_id=$2 AND released_at IS NULL`, couponCode, customerID).Scan(&standing); err != nil {
				return "pricing database unavailable"
			}
			if (coupon{MaxPerCustomer: maxPerCustomer}).customerLimitReached(standing) {
				return errCouponUsedByCustomer.Error()
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO coupon_redemptions(quote_id,code,customer_id) VALUES($1,$2,$3)`,
			quoteID, couponCode, customerID); err != nil {
			return "quote could not be consumed"
		}
	}
	if _, err := tx.Exec(ctx, "UPDATE quotes SET status='USED' WHERE id=$1", quoteID); err != nil {
		return "quote could not be consumed"
	}
	if err := tx.Commit(ctx); err != nil {
		return "quote could not be consumed"
	}
	return ""
}

func (a *pricingApp) GetQuote(ctx context.Context, request *pricingrpc.GetQuoteRequest) (*pricingrpc.GetQuoteResponse, error) {
	if request == nil || request.QuoteID == "" || request.CustomerID == "" {
		return nil, status.Error(codes.NotFound, "quote not found")
	}
	q, err := scanQuote(a.db.QueryRow(ctx, "SELECT "+quoteColumns+" FROM quotes WHERE id=$1 AND customer_id=$2", request.QuoteID, request.CustomerID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, status.Error(codes.NotFound, "quote not found")
	}
	if err != nil {
		return nil, status.Error(codes.Unavailable, "pricing database unavailable")
	}
	if q.Status == "ACTIVE" && time.Now().UTC().After(q.ExpiresAt) {
		_, _ = a.db.Exec(ctx, "UPDATE quotes SET status='EXPIRED' WHERE id=$1", q.ID)
		q.Status = "EXPIRED"
	}
	response := &pricingrpc.GetQuoteResponse{
		ID: q.ID, CartID: q.CartID, CustomerID: q.CustomerID, Currency: q.Currency, TotalMinor: q.TotalMinor,
		Status: q.Status, ExpiresAt: q.ExpiresAt, SubtotalMinor: q.SubtotalMinor, ShippingMinor: q.ShippingMinor,
		DiscountMinor: q.DiscountMinor, VATMinor: q.VATMinor, CouponCode: q.CouponCode,
	}
	for _, line := range q.Lines {
		response.Lines = append(response.Lines, pricingrpc.QuoteLine{ProductID: line.ProductID, Name: line.Name, Quantity: line.Quantity,
			UnitMinor: line.UnitMinor, LineMinor: line.LineMinor, MerchantID: line.MerchantID, MerchantName: line.MerchantName,
			MerchantType: line.MerchantType, VATRateBps: line.VATRateBps, VATMinor: line.VATMinor})
	}
	for _, shipping := range q.Shipping {
		response.Shipping = append(response.Shipping, pricingrpc.ShippingLine{MerchantID: shipping.MerchantID,
			FeeMinor: shipping.FeeMinor, VATMinor: shipping.VATMinor})
	}
	return response, nil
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
	log.Fatal("pricing database is unavailable")
	return nil
}

func (a *pricingApp) health(w http.ResponseWriter, r *http.Request) {
	if dbx.Ping(r.Context(), a.db) != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	httpx.JSON(w, 200, map[string]string{"status": "ok"})
}

// priceWriteAllowed relies on principal.Protect: the role header is present
// only when it came from a gateway-signed token.
func priceWriteAllowed(role string) bool {
	return httpx.IsPlatformAdmin(role)
}

func (a *pricingApp) setPrice(w http.ResponseWriter, r *http.Request) {
	if !priceWriteAllowed(r.Header.Get("X-Principal-Role")) {
		httpx.Error(w, http.StatusForbidden, "administrator role is required")
		return
	}
	var req priceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ProductID == "" || len(req.Currency) != 3 || req.PriceMinor < 0 {
		httpx.Error(w, 400, "valid productId, ISO currency and priceMinor are required")
		return
	}
	req.Currency = strings.ToUpper(req.Currency)
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	if _, err = tx.Exec(r.Context(), "INSERT INTO prices(product_id,currency,price_minor) VALUES($1,$2,$3) ON CONFLICT (product_id,currency) DO UPDATE SET price_minor=EXCLUDED.price_minor,updated_at=now()", req.ProductID, req.Currency, req.PriceMinor); err != nil {
		httpx.Error(w, 500, "could not save price")
		return
	}
	event := contracts.NewEvent(r.Context(), contracts.PricePublished, "pricing", "product", req.ProductID, httpx.CorrelationID(r), "", contracts.PricePublishedData{ProductID: req.ProductID, Currency: req.Currency, PriceMinor: req.PriceMinor}, time.Now().UTC())
	payload, _ := json.Marshal(event)
	if _, err = tx.Exec(r.Context(), "INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)", event.ID, "commerce.pricing.v1", event.Key, payload, event.OccurredAt); err != nil {
		httpx.Error(w, 500, "could not queue price event")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "could not commit price")
		return
	}
	httpx.JSON(w, 200, req)
}

// consumeCatalog keeps the price read model aligned with published catalog
// products. Quotes subsequently read this service-owned copy, rather than a
// browser-provided price or another service's database.
func consumeCatalog(ctx context.Context, a *pricingApp, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.catalog.v1", "pricing-catalog-v1", func(ctx context.Context, raw []byte) error {
		var event contracts.Event[contracts.ProductPublishedData]
		if err := json.Unmarshal(raw, &event); err != nil {
			return err
		}
		if event.Type == contracts.ProductUnpublished {
			var removed contracts.Event[contracts.ProductUnpublishedData]
			if err := json.Unmarshal(raw, &removed); err != nil {
				return err
			}
			if removed.Data.ProductID == "" {
				return eventbus.Permanent(errors.New("unpublished product ID is required"))
			}
			tx, err := a.db.Begin(ctx)
			if err != nil {
				return err
			}
			defer tx.Rollback(ctx)
			tag, err := tx.Exec(ctx, "INSERT INTO processed_events(event_id) VALUES($1) ON CONFLICT DO NOTHING", removed.ID)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return tx.Commit(ctx)
			}
			if _, err := tx.Exec(ctx, "DELETE FROM prices WHERE product_id=$1", removed.Data.ProductID); err != nil {
				return err
			}
			return tx.Commit(ctx)
		}
		if event.Type != contracts.ProductPublished {
			return nil
		}
		if event.Data.ProductID == "" || event.Data.PriceMinor < 0 || len(event.Data.Currency) != 3 {
			return nil
		}
		if event.Data.MerchantID == "" {
			event.Data.MerchantID = "shopclass"
			event.Data.MerchantName = "Pantreg"
			event.Data.MerchantType = "OWN"
		}
		tx, err := a.db.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
		if _, err = tx.Exec(ctx, "INSERT INTO processed_events(event_id) VALUES($1) ON CONFLICT DO NOTHING", event.ID); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO prices(product_id,currency,price_minor,merchant_id,merchant_name,merchant_type,vat_rate_bps,product_name)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8)
			ON CONFLICT (product_id,currency) DO UPDATE SET price_minor=EXCLUDED.price_minor,merchant_id=EXCLUDED.merchant_id,merchant_name=EXCLUDED.merchant_name,merchant_type=EXCLUDED.merchant_type,vat_rate_bps=EXCLUDED.vat_rate_bps,product_name=EXCLUDED.product_name,updated_at=now()`,
			event.Data.ProductID, strings.ToUpper(event.Data.Currency), event.Data.PriceMinor, event.Data.MerchantID, event.Data.MerchantName, event.Data.MerchantType,
			VATRateBps(event.Data.TaxCategory), event.Data.Name); err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		slog.Error("catalog price consumer stopped", "error", err)
	}
}

func (a *pricingApp) createQuote(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, 401, "authenticated customer is required")
		return
	}
	var req quoteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Currency) != 3 || len(req.Lines) == 0 || len(req.Lines) > 50 || len(req.IdempotencyKey) > 256 {
		httpx.Error(w, 400, "valid cart, customer, currency and lines are required")
		return
	}
	if req.CustomerID != "" && req.CustomerID != customerID {
		httpx.Error(w, 403, "customer identity mismatch")
		return
	}
	req.CustomerID = customerID
	if req.QuoteID == "" && req.IdempotencyKey != "" {
		req.QuoteID = quoteIDForRequest(customerID, req.IdempotencyKey)
	}
	if req.CartID == "" && req.QuoteID != "" {
		req.CartID = req.QuoteID
	}
	if req.CartID == "" {
		httpx.Error(w, 400, "cart identifier is required")
		return
	}
	req.Currency = strings.ToUpper(req.Currency)
	couponCode, validCoupon := normalizedCouponCode(req.CouponCode)
	if !validCoupon {
		httpx.Error(w, 400, "coupon code is invalid")
		return
	}
	req.CouponCode = couponCode
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	var existing *quote
	if req.QuoteID != "" {
		found, findErr := getQuoteTx(r.Context(), tx, req.QuoteID)
		if findErr != nil && findErr != pgx.ErrNoRows {
			httpx.Error(w, 500, "could not load existing quote")
			return
		}
		if findErr == nil {
			if !quoteIntentMatches(found, req) {
				httpx.Error(w, 409, "quote id was already used with a different request")
				return
			}
			if found.Status == "USED" || (found.Status == "ACTIVE" && found.ExpiresAt.After(time.Now().UTC())) {
				if err = tx.Commit(r.Context()); err != nil {
					httpx.Error(w, 500, "could not read existing quote")
					return
				}
				httpx.JSON(w, 200, found)
				return
			}
			existing = &found
		}
	}
	productIDs := make([]string, 0, len(req.Lines))
	seenProducts := make(map[string]struct{}, len(req.Lines))
	for _, line := range req.Lines {
		if line.ProductID == "" || line.Quantity < 1 || line.Quantity > 99 {
			httpx.Error(w, 400, "quote lines require productId and positive quantity")
			return
		}
		if _, exists := seenProducts[line.ProductID]; exists {
			// One line per product: orders key lines by (order, product).
			httpx.Error(w, 400, "each product may appear only once; combine quantities into one line")
			return
		}
		seenProducts[line.ProductID] = struct{}{}
		productIDs = append(productIDs, line.ProductID)
	}
	priceRows, err := tx.Query(r.Context(), `SELECT product_id,price_minor,merchant_id,merchant_name,merchant_type,vat_rate_bps,product_name
		FROM prices WHERE currency=$1 AND product_id=ANY($2)`, req.Currency, productIDs)
	if err != nil {
		httpx.Error(w, 500, "could not read prices")
		return
	}
	prices := make(map[string]priceRecord, len(productIDs))
	for priceRows.Next() {
		var productID string
		var price priceRecord
		if err := priceRows.Scan(&productID, &price.UnitMinor, &price.MerchantID, &price.MerchantName, &price.MerchantType, &price.VATRateBps, &price.Name); err != nil {
			priceRows.Close()
			httpx.Error(w, 500, "could not decode prices")
			return
		}
		prices[productID] = price
	}
	if err := priceRows.Err(); err != nil {
		priceRows.Close()
		httpx.Error(w, 500, "could not read prices")
		return
	}
	priceRows.Close()
	lines, subtotal, err := buildQuoteLines(req.Lines, prices)
	if err != nil {
		httpx.Error(w, 422, err.Error())
		return
	}
	var discount int64
	if req.CouponCode != "" {
		found, findErr := loadCoupon(r.Context(), tx, req.CouponCode)
		if errors.Is(findErr, pgx.ErrNoRows) {
			httpx.Error(w, 422, "coupon code was not found")
			return
		}
		if findErr != nil {
			httpx.Error(w, 500, "could not read coupon")
			return
		}
		if found.OwnerCustomerID != "" && found.OwnerCustomerID != req.CustomerID {
			httpx.Error(w, 422, errCouponOtherAccount.Error())
			return
		}
		discount, err = found.discountFor(subtotal, req.Currency, time.Now().UTC())
		if err != nil {
			httpx.Error(w, 422, err.Error())
			return
		}
		if found.MaxPerCustomer != nil {
			// Guest IDs are new for every checkout, so a per-customer limit
			// can only hold for signed-in customers.
			if req.CustomerID == "" || strings.HasPrefix(req.CustomerID, "guest-") {
				httpx.Error(w, 422, errCouponNeedsAccount.Error())
				return
			}
			var standing int64
			if err := tx.QueryRow(r.Context(), `SELECT count(*) FROM coupon_redemptions
				WHERE code=$1 AND customer_id=$2 AND released_at IS NULL`, found.Code, req.CustomerID).Scan(&standing); err != nil {
				httpx.Error(w, 500, "could not read coupon")
				return
			}
			if found.customerLimitReached(standing) {
				httpx.Error(w, 422, errCouponUsedByCustomer.Error())
				return
			}
		}
	}
	quoteTotals := applyTotals(lines, shippingRuleFromEnv(), discount)
	total := quoteTotals.TotalMinor
	breakdown, _ := json.Marshal(quoteTotals)
	expires := time.Now().UTC().Add(15 * time.Minute)
	quoteID := req.QuoteID
	if quoteID == "" {
		quoteID = ids.New()
	}
	q := quote{ID: quoteID, CartID: req.CartID, CustomerID: req.CustomerID, Currency: req.Currency, TotalMinor: total, Status: "ACTIVE", Lines: lines, ExpiresAt: expires,
		CouponCode: req.CouponCode, totals: quoteTotals}
	rawLines, _ := json.Marshal(q.Lines)
	if existing != nil {
		if _, err = tx.Exec(r.Context(), "UPDATE quotes SET cart_id=$2,customer_id=$3,currency=$4,total_minor=$5,status=$6,lines=$7,expires_at=$8,coupon_code=NULLIF($9,''),breakdown=$10 WHERE id=$1", q.ID, q.CartID, q.CustomerID, q.Currency, q.TotalMinor, q.Status, rawLines, q.ExpiresAt, q.CouponCode, breakdown); err != nil {
			httpx.Error(w, 500, "could not refresh expired quote")
			return
		}
	} else {
		tag, insertErr := tx.Exec(r.Context(), "INSERT INTO quotes(id,cart_id,customer_id,currency,total_minor,status,lines,expires_at,coupon_code,breakdown) VALUES($1,$2,$3,$4,$5,$6,$7,$8,NULLIF($9,''),$10) ON CONFLICT(id) DO NOTHING", q.ID, q.CartID, q.CustomerID, q.Currency, q.TotalMinor, q.Status, rawLines, q.ExpiresAt, q.CouponCode, breakdown)
		if insertErr != nil {
			httpx.Error(w, 500, "could not save quote")
			return
		}
		if tag.RowsAffected() == 0 {
			found, findErr := getQuoteTx(r.Context(), tx, q.ID)
			if findErr != nil {
				httpx.Error(w, 500, "could not load existing quote")
				return
			}
			if !quoteIntentMatches(found, req) {
				httpx.Error(w, 409, "quote id was already used with a different request")
				return
			}
			if err = tx.Commit(r.Context()); err != nil {
				httpx.Error(w, 500, "could not read existing quote")
				return
			}
			httpx.JSON(w, 200, found)
			return
		}
	}
	eventLines := make([]contracts.QuoteLineData, 0, len(lines))
	for _, line := range lines {
		eventLines = append(eventLines, contracts.QuoteLineData{ProductID: line.ProductID, Quantity: line.Quantity, UnitMinor: line.UnitMinor, LineMinor: line.LineMinor, MerchantID: line.MerchantID, MerchantName: line.MerchantName, MerchantType: line.MerchantType})
	}
	event := contracts.NewEvent(r.Context(), contracts.QuoteCreated, "pricing", "quote", q.ID, httpx.CorrelationID(r), "", contracts.QuoteCreatedData{QuoteID: q.ID, CartID: q.CartID, CustomerID: q.CustomerID, Currency: q.Currency, TotalMinor: q.TotalMinor, ExpiresAt: q.ExpiresAt.Format(time.RFC3339), Lines: eventLines}, time.Now().UTC())
	payload, _ := json.Marshal(event)
	if _, err = tx.Exec(r.Context(), "INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)", event.ID, "commerce.pricing.v1", event.Key, payload, event.OccurredAt); err != nil {
		httpx.Error(w, 500, "could not queue quote event")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "could not commit quote")
		return
	}
	httpx.JSON(w, 201, q)
}

func quoteIDForRequest(customerID, idempotencyKey string) string {
	intent := fmt.Sprintf("%d:%s:%s", len(customerID), customerID, idempotencyKey)
	hash := sha256.Sum256([]byte(intent))
	return hex.EncodeToString(hash[:])
}

func buildQuoteLines(requested []quoteRequestLine, prices map[string]priceRecord) ([]quoteLine, int64, error) {
	const maxInt64 = int64(^uint64(0) >> 1)
	lines := make([]quoteLine, 0, len(requested))
	var total int64
	for _, line := range requested {
		price, ok := prices[line.ProductID]
		if !ok {
			return nil, 0, fmt.Errorf("price unavailable for one or more products")
		}
		quantity := int64(line.Quantity)
		if price.UnitMinor > 0 && quantity > maxInt64/price.UnitMinor {
			return nil, 0, fmt.Errorf("quote total exceeds supported amount")
		}
		lineMinor := price.UnitMinor * quantity
		if total > maxInt64-lineMinor {
			return nil, 0, fmt.Errorf("quote total exceeds supported amount")
		}
		total += lineMinor
		lines = append(lines, quoteLine{
			ProductID: line.ProductID, Name: price.Name, Quantity: line.Quantity, UnitMinor: price.UnitMinor,
			LineMinor: lineMinor, MerchantID: price.MerchantID, MerchantName: price.MerchantName,
			MerchantType: price.MerchantType, VATRateBps: price.VATRateBps,
		})
	}
	return lines, total, nil
}

func getQuoteTx(ctx context.Context, tx pgx.Tx, id string) (quote, error) {
	return scanQuote(tx.QueryRow(ctx, "SELECT "+quoteColumns+" FROM quotes WHERE id=$1 FOR UPDATE", id))
}

// loadCoupon reads a coupon definition.
func loadCoupon(ctx context.Context, tx pgx.Tx, code string) (coupon, error) {
	var c coupon
	err := tx.QueryRow(ctx, `SELECT code,percent_bps,amount_minor,COALESCE(currency,''),min_subtotal_minor,starts_at,ends_at,
		max_redemptions,max_per_customer,redemptions,active,COALESCE(owner_customer_id,'') FROM coupons WHERE code=$1`, code).Scan(&c.Code, &c.PercentBps, &c.AmountMinor,
		&c.Currency, &c.MinSubtotalMinor, &c.StartsAt, &c.EndsAt, &c.MaxRedemptions, &c.MaxPerCustomer, &c.Redemptions, &c.Active, &c.OwnerCustomerID)
	return c, err
}

func quoteIntentMatches(existing quote, req quoteRequest) bool {
	if existing.CartID != req.CartID ||
		existing.CustomerID != req.CustomerID ||
		existing.CouponCode != req.CouponCode ||
		existing.Currency != req.Currency ||
		len(existing.Lines) != len(req.Lines) {
		return false
	}
	for i, line := range req.Lines {
		if existing.Lines[i].ProductID != line.ProductID || existing.Lines[i].Quantity != line.Quantity {
			return false
		}
	}
	return true
}

func (a *pricingApp) getQuote(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, 401, "authenticated customer is required")
		return
	}
	q, err := scanQuote(a.db.QueryRow(r.Context(), "SELECT "+quoteColumns+" FROM quotes WHERE id=$1 AND customer_id=$2",
		r.PathValue("id"), customerID))
	if err != nil {
		httpx.Error(w, 404, "quote not found")
		return
	}
	if q.Status == "ACTIVE" && time.Now().UTC().After(q.ExpiresAt) {
		_, _ = a.db.Exec(r.Context(), "UPDATE quotes SET status='EXPIRED' WHERE id=$1", q.ID)
		q.Status = "EXPIRED"
	}
	httpx.JSON(w, 200, q)
}

func (a *pricingApp) useQuote(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, 401, "authenticated customer is required")
		return
	}
	if message := a.consumeQuote(r.Context(), r.PathValue("id"), customerID); message != "" {
		status := http.StatusConflict
		if message == "quote not found" {
			status = http.StatusNotFound
		}
		httpx.Error(w, status, message)
		return
	}
	httpx.JSON(w, 200, map[string]string{"status": "USED"})
}

// Coupon administration (platform-funded promotions).
type couponRequest struct {
	Code             string     `json:"code"`
	PercentBps       int64      `json:"percentBps"`
	AmountMinor      int64      `json:"amountMinor"`
	Currency         string     `json:"currency"`
	MinSubtotalMinor int64      `json:"minSubtotalMinor"`
	StartsAt         *time.Time `json:"startsAt"`
	EndsAt           *time.Time `json:"endsAt"`
	MaxRedemptions   *int64     `json:"maxRedemptions"`
	MaxPerCustomer   *int64     `json:"maxPerCustomer"`
}

func (a *pricingApp) createCoupon(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.CatalogModerate) {
		return
	}
	var req couponRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
		httpx.Error(w, 400, "invalid coupon")
		return
	}
	code, ok := normalizedCouponCode(req.Code)
	percentValid := req.PercentBps > 0 && req.PercentBps <= 10000 && req.AmountMinor == 0
	amountValid := req.AmountMinor > 0 && req.PercentBps == 0 && len(req.Currency) == 3
	if !ok || code == "" || !(percentValid || amountValid) || req.MinSubtotalMinor < 0 ||
		(req.MaxRedemptions != nil && *req.MaxRedemptions < 1) ||
		(req.MaxPerCustomer != nil && *req.MaxPerCustomer < 1) ||
		(req.StartsAt != nil && req.EndsAt != nil && !req.EndsAt.After(*req.StartsAt)) {
		httpx.Error(w, 400, "coupon needs a code and either percentBps (1-10000) or amountMinor with currency")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	tag, err := tx.Exec(r.Context(), `INSERT INTO coupons(code,percent_bps,amount_minor,currency,min_subtotal_minor,starts_at,ends_at,max_redemptions,max_per_customer,created_by)
		VALUES($1,$2,$3,NULLIF(upper($4),''),$5,$6,$7,$8,$9,$10) ON CONFLICT(code) DO NOTHING`,
		code, req.PercentBps, req.AmountMinor, req.Currency, req.MinSubtotalMinor, req.StartsAt, req.EndsAt, req.MaxRedemptions,
		req.MaxPerCustomer, r.Header.Get("X-Customer-ID"))
	if err != nil {
		httpx.Error(w, 500, "could not save coupon")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, 409, "coupon code already exists")
		return
	}
	if err := audit.Record(r.Context(), tx, r, "pricing", "coupon.create", "coupon", code, couponDiscount(req)); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not record the activity log")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "could not save coupon")
		return
	}
	httpx.JSON(w, 201, map[string]string{"code": code})
}

// couponDiscount describes a coupon's discount for the activity log, e.g.
// "10% off" or "5.00 EUR off".
func couponDiscount(req couponRequest) string {
	if req.PercentBps > 0 {
		return fmt.Sprintf("%g%% off", float64(req.PercentBps)/100)
	}
	return fmt.Sprintf("%d.%02d %s off", req.AmountMinor/100, req.AmountMinor%100, strings.ToUpper(req.Currency))
}

func (a *pricingApp) listCoupons(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.CatalogModerate) {
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT code,percent_bps,amount_minor,COALESCE(currency,''),min_subtotal_minor,starts_at,ends_at,
		max_redemptions,max_per_customer,redemptions,active FROM coupons ORDER BY created_at DESC LIMIT 200`)
	if err != nil {
		httpx.Error(w, 500, "could not read coupons")
		return
	}
	defer rows.Close()
	out := []coupon{}
	for rows.Next() {
		var c coupon
		if err := rows.Scan(&c.Code, &c.PercentBps, &c.AmountMinor, &c.Currency, &c.MinSubtotalMinor, &c.StartsAt, &c.EndsAt,
			&c.MaxRedemptions, &c.MaxPerCustomer, &c.Redemptions, &c.Active); err != nil {
			httpx.Error(w, 500, "could not read coupons")
			return
		}
		out = append(out, c)
	}
	httpx.JSON(w, 200, map[string]any{"items": out})
}

func (a *pricingApp) deactivateCoupon(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.CatalogModerate) {
		return
	}
	code, _ := normalizedCouponCode(r.PathValue("code"))
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	// Only a coupon that was active is changed and logged; deactivating it
	// again answers the same without a second activity entry.
	tag, err := tx.Exec(r.Context(), `UPDATE coupons SET active=FALSE WHERE code=$1 AND active`, code)
	if err != nil {
		httpx.Error(w, 500, "could not update coupon")
		return
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		if err := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM coupons WHERE code=$1)`, code).Scan(&exists); err != nil {
			httpx.Error(w, 500, "could not update coupon")
			return
		}
		if !exists {
			httpx.Error(w, 404, "coupon not found")
			return
		}
		httpx.JSON(w, 200, map[string]string{"code": code, "status": "INACTIVE"})
		return
	}
	if err := audit.Record(r.Context(), tx, r, "pricing", "coupon.deactivate", "coupon", code, ""); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not record the activity log")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "could not update coupon")
		return
	}
	httpx.JSON(w, 200, map[string]string{"code": code, "status": "INACTIVE"})
}

func relay(ctx context.Context, db *pgxpool.Pool, brokers []string) {
	eventbus.RunOutboxRelay(ctx, db, brokers)
}

// consumeOrders returns coupon uses for orders that never happened.
func consumeOrders(ctx context.Context, a *pricingApp, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.orders.v1", "pricing-orders-v1", a.handleOrderEvent)
	if err != nil {
		slog.Error("orders consumer stopped", "error", err)
	}
}

// handleOrderEvent links an order to the coupon redemption of its quote
// (OrderPlaced) and returns that use when the order fails or is cancelled.
// Events of one order share a partition key, so OrderPlaced is handled
// before its OrderFailed or OrderCancelled. Refunds after delivery are not
// cancellations: the coupon was used. Each use is returned at most once.
func (a *pricingApp) handleOrderEvent(ctx context.Context, raw []byte) error {
	var envelope struct {
		ID   string `json:"id"`
		Type string `json:"type"`
		Data struct {
			OrderID string `json:"orderId"`
			QuoteID string `json:"quoteId"`
			Reason  string `json:"reason"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return eventbus.Permanent(fmt.Errorf("decode order event: %w", err))
	}
	switch envelope.Type {
	case contracts.OrderPlaced, contracts.OrderFailed, contracts.OrderCancelled:
	default:
		return nil
	}
	if envelope.ID == "" || envelope.Data.OrderID == "" {
		return eventbus.Permanent(errors.New("order event needs an ID and an order ID"))
	}
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, "INSERT INTO processed_events(event_id) VALUES($1) ON CONFLICT DO NOTHING", envelope.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return tx.Commit(ctx)
	}
	if envelope.Type == contracts.OrderPlaced {
		if envelope.Data.QuoteID != "" {
			if _, err := tx.Exec(ctx, `UPDATE coupon_redemptions SET order_id=$2
				WHERE quote_id=$1 AND order_id IS NULL`, envelope.Data.QuoteID, envelope.Data.OrderID); err != nil {
				return err
			}
		}
		return tx.Commit(ctx)
	}
	reason := envelope.Type[strings.LastIndex(envelope.Type, ".")+1:]
	if envelope.Data.Reason != "" {
		reason += ": " + envelope.Data.Reason
	}
	var code string
	err = tx.QueryRow(ctx, `UPDATE coupon_redemptions SET released_at=now(),release_reason=left($2,200)
		WHERE order_id=$1 AND released_at IS NULL RETURNING code`, envelope.Data.OrderID, reason).Scan(&code)
	if errors.Is(err, pgx.ErrNoRows) {
		return tx.Commit(ctx) // no coupon on this order, or already returned
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE coupons SET redemptions=redemptions-1 WHERE code=$1 AND redemptions>0`, code); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
