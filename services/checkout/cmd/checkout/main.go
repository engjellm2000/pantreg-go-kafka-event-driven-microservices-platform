package main

import (
	"context"
	"embed"
	"encoding/json"
	"io"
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
	"github.com/shopclass/commerce/platform/grpcx"
	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/idempotency"
	"github.com/shopclass/commerce/platform/ids"
	"github.com/shopclass/commerce/platform/migrate"
	"github.com/shopclass/commerce/platform/pricingrpc"
	"github.com/shopclass/commerce/platform/principal"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

//go:embed migrations/*.sql
var migrations embed.FS

type request struct {
	CustomerID    string                        `json:"customerId"`
	QuoteID       string                        `json:"quoteId"`
	PaymentMethod string                        `json:"paymentMethod"`
	Contact       contracts.ContactData         `json:"contact"`
	Delivery      contracts.DeliveryAddressData `json:"delivery"`
}

type quote struct {
	ID         string `json:"id"`
	CartID     string `json:"cartId"`
	CustomerID string `json:"customerId"`
	Currency   string `json:"currency"`
	TotalMinor int64  `json:"totalMinor"`
	Status     string `json:"status"`
	Lines      []struct {
		ProductID    string `json:"productId"`
		Name         string `json:"name"`
		Quantity     int    `json:"quantity"`
		UnitMinor    int64  `json:"unitMinor"`
		MerchantID   string `json:"merchantId"`
		MerchantName string `json:"merchantName"`
		MerchantType string `json:"merchantType"`
		VATRateBps   int64  `json:"vatRateBps"`
		VATMinor     int64  `json:"vatMinor"`
	} `json:"lines"`
	SubtotalMinor int64                        `json:"subtotalMinor"`
	ShippingMinor int64                        `json:"shippingMinor"`
	DiscountMinor int64                        `json:"discountMinor"`
	VATMinor      int64                        `json:"vatMinor"`
	CouponCode    string                       `json:"couponCode"`
	Shipping      []contracts.ShippingLineData `json:"shipping"`
}

type checkout struct {
	ID         string `json:"id"`
	Status     string `json:"status"`
	TotalMinor int64  `json:"totalMinor"`
	Currency   string `json:"currency"`
}

type app struct {
	db         *pgxpool.Pool
	pricingRPC *grpc.ClientConn
	pricingURL string
}

const pricingRPCTimeout = 3 * time.Second

// pricingUnavailable reports whether a pricing RPC failed for a reason a
// retry can fix (timeout, outage), as opposed to pricing rejecting the quote.
// Those map to 503 rather than 409/422, so clients retry instead of giving up.
// quoteRefusal is the message shown when pricing refuses to consume a quote.
// Coupon reasons (used up, already used by this customer, sign in required)
// are written for shoppers and passed on; anything else stays generic.
func quoteRefusal(pricingMessage string) string {
	if strings.Contains(strings.ToLower(pricingMessage), "coupon") {
		return pricingMessage
	}
	return "quote could not be consumed"
}

func pricingUnavailable(err error) bool {
	switch status.Code(err) {
	case codes.Unavailable, codes.DeadlineExceeded, codes.ResourceExhausted, codes.Aborted:
		return true
	}
	return false
}

var pricingHTTPClient = &http.Client{Timeout: 3 * time.Second}

func pricingCallContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, pricingRPCTimeout)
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
	var pricingConn *grpc.ClientConn
	var pricingURL string
	if target := strings.TrimSpace(os.Getenv("PRICING_GRPC_URL")); target != "" {
		conn, err := grpcx.Dial(ctx, target)
		if err != nil {
			log.Fatalf("configure pricing gRPC client: %v", err)
		}
		pricingConn = conn
		defer pricingConn.Close()
	} else {
		pricingURL = strings.TrimRight(requiredEnv("PRICING_URL"), "/")
	}
	a := &app{db: db, pricingRPC: pricingConn, pricingURL: pricingURL}
	brokers := strings.Split(requiredEnv("KAFKA_BOOTSTRAP_SERVERS"), ",")
	go relay(ctx, db, brokers)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.health)
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) { httpx.JSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /readyz", a.health)
	mux.HandleFunc("POST /v1/checkouts", a.start)
	mux.HandleFunc("GET /v1/checkouts/{id}", a.get)
	slog.Info("checkout listening", "address", ":8085")
	if err := httpx.Serve(ctx, httpx.NewServer(":8085", httpx.Correlation(principal.Protect(httpx.WithPoolAndOutboxMetrics(mux, os.Getenv("METRICS_TOKEN"), db))))); err != nil {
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
	log.Fatal("checkout database is unavailable")
	return nil
}

func (a *app) health(w http.ResponseWriter, r *http.Request) {
	if dbx.Ping(r.Context(), a.db) != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	httpx.JSON(w, 200, map[string]string{"status": "ok"})
}

// rejectUnusableQuote answers a checkout whose quote can no longer be used.
// A duplicate of a request that is still committing (same idempotency key,
// e.g. a double-click) passes the early idempotency lookup, then finds the
// quote already consumed by the original and used to get 422 although the
// order was placed. Reserving the key waits for the original transaction:
// the duplicate then gets the original response (or "in progress"). Only a
// request that owns the key is told the quote is unusable; its reservation
// is rolled back so a retry with a fresh quote can proceed.
func (a *app) rejectUnusableQuote(w http.ResponseWriter, r *http.Request, customerID, key, requestHash, message string) {
	tx, err := a.db.Begin(r.Context())
	if err == nil {
		defer tx.Rollback(r.Context())
		result, replay, mismatch, pending, reserveErr := idempotency.ReplayOrReserve(tx, r.Context(), customerID, "POST /v1/checkouts", key, requestHash)
		switch {
		case reserveErr != nil:
		case mismatch:
			httpx.Error(w, 409, "idempotency key was already used with a different request")
			return
		case replay:
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(result.Status)
			_, _ = w.Write(result.Body)
			return
		case pending:
			httpx.Error(w, 409, "the original request is still in progress")
			return
		}
	}
	httpx.Error(w, 422, message)
}

func (a *app) start(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, 401, "authenticated customer is required")
		return
	}
	idempotencyKey := r.Header.Get("Idempotency-Key")
	if idempotencyKey == "" {
		httpx.Error(w, 400, "Idempotency-Key is required")
		return
	}
	var q request
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		httpx.Error(w, 400, "quoteId, contact, and delivery details are required")
		return
	}
	if q.CustomerID != "" && q.CustomerID != customerID {
		httpx.Error(w, 403, "customer identity mismatch")
		return
	}
	q.CustomerID = customerID
	if q.QuoteID == "" || !validCheckoutDetails(q) {
		httpx.Error(w, 400, "quoteId, contact, and delivery details are required")
		return
	}
	q.PaymentMethod = normalizedPaymentMethod(q.PaymentMethod)
	if q.PaymentMethod == "" {
		httpx.Error(w, 400, "unsupported payment method")
		return
	}
	requestBody, _ := json.Marshal(q)
	requestHash := idempotency.Hash(requestBody)

	// Answer retries of a finished request without remote calls, then read
	// the quote before opening a transaction so no database connection is
	// held across the pricing round trip.
	if previous, found, lookupErr := idempotency.Lookup(r.Context(), a.db, customerID, "POST /v1/checkouts", idempotencyKey); lookupErr != nil {
		httpx.Error(w, 503, "idempotency record unavailable")
		return
	} else if found {
		if previous.RequestHash != requestHash {
			httpx.Error(w, 409, "idempotency key was already used with a different request")
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(previous.Status)
		_, _ = w.Write(previous.Body)
		return
	}

	var immutableQuote quote
	if a.pricingRPC != nil {
		var response pricingrpc.GetQuoteResponse
		rpcCtx, cancel := pricingCallContext(r.Context())
		rpcErr := pricingrpc.GetQuote(rpcCtx, a.pricingRPC, &pricingrpc.GetQuoteRequest{QuoteID: q.QuoteID, CustomerID: customerID}, &response)
		cancel()
		if pricingUnavailable(rpcErr) {
			httpx.Error(w, 503, "pricing service unavailable")
			return
		}
		if rpcErr != nil {
			a.rejectUnusableQuote(w, r, customerID, idempotencyKey, requestHash, "quote is unavailable or expired")
			return
		}
		immutableQuote.ID, immutableQuote.CartID, immutableQuote.CustomerID, immutableQuote.Currency = response.ID, response.CartID, response.CustomerID, response.Currency
		immutableQuote.TotalMinor, immutableQuote.Status = response.TotalMinor, response.Status
		immutableQuote.SubtotalMinor, immutableQuote.ShippingMinor = response.SubtotalMinor, response.ShippingMinor
		immutableQuote.DiscountMinor, immutableQuote.VATMinor, immutableQuote.CouponCode = response.DiscountMinor, response.VATMinor, response.CouponCode
		for _, shipping := range response.Shipping {
			immutableQuote.Shipping = append(immutableQuote.Shipping, contracts.ShippingLineData{MerchantID: shipping.MerchantID,
				FeeMinor: shipping.FeeMinor, VATMinor: shipping.VATMinor})
		}
		for _, line := range response.Lines {
			immutableQuote.Lines = append(immutableQuote.Lines, struct {
				ProductID    string `json:"productId"`
				Name         string `json:"name"`
				Quantity     int    `json:"quantity"`
				UnitMinor    int64  `json:"unitMinor"`
				MerchantID   string `json:"merchantId"`
				MerchantName string `json:"merchantName"`
				MerchantType string `json:"merchantType"`
				VATRateBps   int64  `json:"vatRateBps"`
				VATMinor     int64  `json:"vatMinor"`
			}{line.ProductID, line.Name, line.Quantity, line.UnitMinor, line.MerchantID, line.MerchantName, line.MerchantType, line.VATRateBps, line.VATMinor})
		}
	} else {
		quoteRequest, requestErr := http.NewRequestWithContext(r.Context(), http.MethodGet, a.pricingURL+"/v1/quotes/"+q.QuoteID, nil)
		if requestErr != nil {
			httpx.Error(w, 400, "invalid quote reference")
			return
		}
		principal.Forward(r, quoteRequest)
		resp, requestErr := pricingHTTPClient.Do(quoteRequest)
		if requestErr != nil {
			httpx.Error(w, 503, "pricing service unavailable")
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			a.rejectUnusableQuote(w, r, customerID, idempotencyKey, requestHash, "quote is unavailable or expired")
			return
		}
		if requestErr := json.NewDecoder(resp.Body).Decode(&immutableQuote); requestErr != nil {
			httpx.Error(w, 422, "quote is invalid")
			return
		}
	}
	if immutableQuote.Status != "ACTIVE" && immutableQuote.CustomerID == q.CustomerID {
		a.rejectUnusableQuote(w, r, customerID, idempotencyKey, requestHash, "quote is invalid")
		return
	}
	if immutableQuote.Status != "ACTIVE" || immutableQuote.CustomerID != q.CustomerID ||
		immutableQuote.TotalMinor < 0 || len(immutableQuote.Currency) != 3 ||
		len(immutableQuote.Lines) == 0 {
		httpx.Error(w, 422, "quote is invalid")
		return
	}
	productID := immutableQuote.Lines[0].ProductID // legacy compatibility column
	quantity := immutableQuote.Lines[0].Quantity   // legacy compatibility column
	currency := strings.ToUpper(immutableQuote.Currency)
	lines := make([]contracts.OrderLineData, 0, len(immutableQuote.Lines))
	for _, line := range immutableQuote.Lines {
		if line.ProductID == "" || line.Quantity < 1 {
			httpx.Error(w, 422, "quote contains an invalid line")
			return
		}
		if line.UnitMinor < 0 {
			httpx.Error(w, 422, "quote contains an invalid price")
			return
		}
		lines = append(lines, contracts.OrderLineData{ProductID: line.ProductID, Name: line.Name, Quantity: line.Quantity, UnitPriceMinor: line.UnitMinor,
			MerchantID: line.MerchantID, MerchantName: line.MerchantName, MerchantType: line.MerchantType,
			VATRateBps: line.VATRateBps, VATMinor: line.VATMinor})
	}
	breakdown := quoteBreakdown(immutableQuote)
	if breakdown.SubtotalMinor+breakdown.ShippingMinor-breakdown.DiscountMinor != immutableQuote.TotalMinor {
		httpx.Error(w, 422, "quote totals are inconsistent")
		return
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	result, replay, mismatch, pending, err := idempotency.ReplayOrReserve(tx, r.Context(), customerID, "POST /v1/checkouts", idempotencyKey, requestHash)
	if err != nil {
		httpx.Error(w, 503, "idempotency record unavailable")
		return
	}
	if mismatch {
		httpx.Error(w, 409, "idempotency key was already used with a different request")
		return
	}
	if replay {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(result.Status)
		_, _ = w.Write(result.Body)
		return
	}
	if pending {
		httpx.Error(w, 409, "the original request is still in progress")
		return
	}

	existing := checkout{ID: ids.New(), Status: "STARTED", TotalMinor: immutableQuote.TotalMinor, Currency: currency}
	if _, err = tx.Exec(r.Context(),
		"INSERT INTO checkouts(id,customer_id,product_id,quantity,total_minor,currency,status,idempotency_key,quote_id,contact_name,contact_email,contact_phone,delivery_address,delivery_city,delivery_postal_code,delivery_note) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)",
		existing.ID, q.CustomerID, productID, quantity, immutableQuote.TotalMinor, currency, existing.Status, idempotencyKey, q.QuoteID, q.Contact.Name, q.Contact.Email, q.Contact.Phone, q.Delivery.Address, q.Delivery.City, q.Delivery.PostalCode, q.Delivery.Note); err != nil {
		httpx.Error(w, 500, "could not start checkout")
		return
	}
	event := contracts.NewEvent(r.Context(), contracts.CheckoutStarted, "checkout", "checkout", existing.ID, httpx.CorrelationID(r), "", contracts.CheckoutStartedData{CheckoutID: existing.ID, CustomerID: q.CustomerID, PaymentMethod: q.PaymentMethod, ProductID: productID, Quantity: quantity, TotalMinor: immutableQuote.TotalMinor, Currency: currency, QuoteID: q.QuoteID, Lines: lines, Contact: q.Contact, Delivery: q.Delivery, Breakdown: &breakdown}, time.Now().UTC())
	payload, _ := json.Marshal(event)
	if _, err = tx.Exec(r.Context(), "INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)",
		event.ID, "commerce.checkout.v1", event.Key, payload, event.OccurredAt); err != nil {
		httpx.Error(w, 500, "could not queue checkout event")
		return
	}
	if a.pricingRPC != nil {
		rpcCtx, cancel := pricingCallContext(r.Context())
		rpcErr := pricingrpc.UseQuote(rpcCtx, a.pricingRPC, &pricingrpc.UseQuoteRequest{QuoteID: q.QuoteID, CustomerID: customerID}, &pricingrpc.UseQuoteResponse{})
		cancel()
		if pricingUnavailable(rpcErr) {
			httpx.Error(w, 503, "pricing service unavailable")
			return
		}
		if rpcErr != nil {
			httpx.Error(w, 409, quoteRefusal(status.Convert(rpcErr).Message()))
			return
		}
	} else {
		useRequest, requestErr := http.NewRequestWithContext(r.Context(), http.MethodPost, a.pricingURL+"/v1/quotes/"+q.QuoteID+"/use", nil)
		if requestErr != nil {
			httpx.Error(w, 500, "could not consume quote")
			return
		}
		principal.Forward(r, useRequest)
		useResponse, requestErr := pricingHTTPClient.Do(useRequest)
		if requestErr != nil {
			httpx.Error(w, 503, "pricing service unavailable")
			return
		}
		var refusal struct {
			Error string `json:"error"`
		}
		if useResponse.StatusCode != 200 {
			_ = json.NewDecoder(io.LimitReader(useResponse.Body, 4096)).Decode(&refusal)
		}
		useResponse.Body.Close()
		if useResponse.StatusCode != 200 {
			httpx.Error(w, 409, quoteRefusal(refusal.Error))
			return
		}
	}
	responseBody, _ := json.Marshal(existing)
	if err = idempotency.StoreResponse(tx, r.Context(), customerID, "POST /v1/checkouts", idempotencyKey, 202, responseBody); err != nil {
		httpx.Error(w, 500, "could not persist checkout response")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "could not commit checkout")
		return
	}
	httpx.JSON(w, 202, existing)
}

// quoteBreakdown returns the price breakdown; quotes created before VAT and
// shipping existed are merchandise-only.
func quoteBreakdown(q quote) contracts.PriceBreakdownData {
	breakdown := contracts.PriceBreakdownData{SubtotalMinor: q.SubtotalMinor, ShippingMinor: q.ShippingMinor,
		DiscountMinor: q.DiscountMinor, VATMinor: q.VATMinor, CouponCode: q.CouponCode, Shipping: q.Shipping}
	if breakdown.SubtotalMinor == 0 && breakdown.ShippingMinor == 0 && breakdown.DiscountMinor == 0 {
		breakdown.SubtotalMinor = q.TotalMinor
	}
	return breakdown
}

func validCheckoutDetails(q request) bool {
	return len(strings.TrimSpace(q.Contact.Name)) <= 160 && strings.TrimSpace(q.Contact.Name) != "" &&
		len(strings.TrimSpace(q.Contact.Email)) <= 254 && strings.Contains(q.Contact.Email, "@") &&
		len(strings.TrimSpace(q.Contact.Phone)) <= 50 && strings.TrimSpace(q.Contact.Phone) != "" &&
		len(strings.TrimSpace(q.Delivery.Address)) <= 300 && strings.TrimSpace(q.Delivery.Address) != "" &&
		len(strings.TrimSpace(q.Delivery.City)) <= 120 && strings.TrimSpace(q.Delivery.City) != "" &&
		len(q.Delivery.PostalCode) <= 32 && len(q.Delivery.Note) <= 1000
}

func normalizedPaymentMethod(method string) string {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case "", "COD":
		return "COD"
	case "RAIFFEISEN":
		return "RAIFFEISEN"
	case "INSTALLMENT_NLB", "INSTALLMENT_RAIFFEISEN", "INSTALLMENT_TEB", "INSTALLMENT_PROCREDIT":
		// No bank-approval workflow exists yet: accepting these would create
		// orders that always expire. Enable only with that integration.
		if os.Getenv("CHECKOUT_INSTALLMENTS_ENABLED") != "true" {
			return ""
		}
		return strings.ToUpper(strings.TrimSpace(method))
	default:
		return ""
	}
}

func (a *app) get(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, 401, "authenticated customer is required")
		return
	}
	var c checkout
	if a.db.QueryRow(r.Context(), "SELECT id,status,total_minor,currency FROM checkouts WHERE id=$1 AND customer_id=$2", r.PathValue("id"), customerID).Scan(&c.ID, &c.Status, &c.TotalMinor, &c.Currency) != nil {
		httpx.Error(w, 404, "checkout not found")
		return
	}
	httpx.JSON(w, 200, c)
}

func relay(ctx context.Context, db *pgxpool.Pool, brokers []string) {
	eventbus.RunOutboxRelay(ctx, db, brokers)
}
