package main

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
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

type request struct {
	OrderID   string `json:"orderId"`
	ProductID string `json:"productId"`
	Quantity  int    `json:"quantity"`
}

// stockRequest sets the physical, not-yet-dispatched quantity of a product.
// availableQuantity is accepted as a legacy alias for onHandQuantity.
type stockRequest struct {
	ProductID         string `json:"productId"`
	OnHandQuantity    *int   `json:"onHandQuantity"`
	AvailableQuantity *int   `json:"availableQuantity"`
}

func (q stockRequest) onHand() (int, bool) {
	value := q.OnHandQuantity
	if value == nil {
		value = q.AvailableQuantity
	}
	if value == nil || *value < 0 || *value > 1_000_000 {
		return 0, false
	}
	return *value, true
}

// setOnHand stores a physical count. It refuses counts below units already
// held or sold-but-undispatched, which would otherwise oversell.
func setOnHand(ctx context.Context, db *pgxpool.Pool, productID string, onHand int) (map[string]any, int, string) {
	var reserved, available int
	err := db.QueryRow(ctx, `INSERT INTO stock(product_id,on_hand,reserved) VALUES($1,$2,0)
		ON CONFLICT(product_id) DO UPDATE SET on_hand=EXCLUDED.on_hand,updated_at=now()
		WHERE stock.reserved <= EXCLUDED.on_hand
		RETURNING reserved,available_quantity`, productID, onHand).Scan(&reserved, &available)
	if errors.Is(err, pgx.ErrNoRows) {
		var held int
		_ = db.QueryRow(ctx, `SELECT reserved FROM stock WHERE product_id=$1`, productID).Scan(&held)
		return nil, http.StatusConflict, fmt.Sprintf("on-hand quantity cannot be below the %d units already reserved or awaiting dispatch", held)
	}
	if err != nil {
		return nil, http.StatusServiceUnavailable, "could not update stock"
	}
	return map[string]any{"productId": productID, "onHandQuantity": onHand, "reservedQuantity": reserved,
		"availableQuantity": available, "tracked": true}, http.StatusOK, ""
}

type stockAlertRequest struct {
	ProductID string `json:"productId"`
	// ProductName is the name the storefront shows, used only in the email to
	// the shopper's own verified address.
	ProductName string `json:"productName"`
}
type stockAlert struct {
	ProductID  string     `json:"productId"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"createdAt"`
	NotifiedAt *time.Time `json:"notifiedAt,omitempty"`
}
type service struct{ db *pgxpool.Pool }

const reservationExpiryTimeout = 5 * time.Second
const maxStockAlertsPerCustomer = 100
const stockAlertBatchSize = 50

func reservationExpiryContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, reservationExpiryTimeout)
}

func main() {
	httpx.RefuseDevelopmentSecrets()
	ctx, stop := httpx.NewSignalContext()
	defer stop()
	db := connect(ctx, requiredEnv("DATABASE_URL"))
	defer db.Close()
	if err := migrate.Apply(ctx, db, migrations, "migrations"); err != nil {
		log.Fatal(err)
	}
	s := &service{db}
	if os.Getenv("INVENTORY_SEED_DEMO_STOCK") == "true" {
		if err := seedDemoStock(ctx, s); err != nil {
			log.Fatalf("seed demo stock: %v", err)
		}
	}
	brokers := strings.Split(requiredEnv("KAFKA_BOOTSTRAP_SERVERS"), ",")
	go relay(ctx, db, brokers)
	go consumeOrderPlaced(ctx, s, brokers)
	go consumePaymentCaptured(ctx, s, brokers)
	go expireReservations(ctx, s)
	go consumeFulfilment(ctx, s, brokers)
	go consumeFraudDecisions(ctx, s, brokers)
	m := http.NewServeMux()
	m.HandleFunc("GET /healthz", s.health)
	m.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) { httpx.JSON(w, 200, map[string]string{"status": "ok"}) })
	m.HandleFunc("GET /readyz", s.health)
	m.HandleFunc("GET /v1/stock/{productId}", s.stockAvailability)
	m.HandleFunc("PUT /v1/stock", s.upsertStock)
	m.HandleFunc("GET /internal/stock/{productId}", s.internalStock)
	m.HandleFunc("PUT /internal/stock/{productId}", s.internalSetStock)
	m.HandleFunc("GET /v1/stock-alerts", s.listStockAlerts)
	m.HandleFunc("POST /v1/stock-alerts", s.createStockAlert)
	m.HandleFunc("DELETE /v1/stock-alerts/{productId}", s.deleteStockAlert)
	go s.dispatchStockAlerts(ctx)
	if err := httpx.Serve(ctx, httpx.NewServer(":8082", httpx.Correlation(principal.Protect(httpx.WithPoolAndOutboxMetrics(m, os.Getenv("METRICS_TOKEN"), s.db))))); err != nil {
		log.Fatal(err)
	}
}
func requiredEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("%s is required", key)
	}
	return v
}
func connect(ctx context.Context, url string) *pgxpool.Pool {
	var p *pgxpool.Pool
	var err error
	for deadline := time.Now().Add(45 * time.Second); time.Now().Before(deadline); time.Sleep(time.Second) {
		p, err = dbx.NewPool(ctx, url)
		if err == nil {
			err = dbx.Ping(ctx, p)
			if err == nil {
				return p
			}
			p.Close()
		}
	}
	log.Fatalf("connect database: %v", err)
	return nil
}
func (s *service) health(w http.ResponseWriter, r *http.Request) {
	if err := dbx.Ping(r.Context(), s.db); err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	httpx.JSON(w, 200, map[string]string{"status": "ok"})
}
func (s *service) stockAvailability(w http.ResponseWriter, r *http.Request) {
	productID := strings.TrimSpace(r.PathValue("productId"))
	if productID == "" || len(productID) > 160 {
		httpx.Error(w, http.StatusBadRequest, "a valid product ID is required")
		return
	}
	var tracked, available bool
	if err := s.db.QueryRow(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM stock WHERE product_id=$1),
			COALESCE((SELECT available_quantity > 0 FROM stock WHERE product_id=$1),false)`,
		productID).Scan(&tracked, &available); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read stock availability")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"productId": productID, "tracked": tracked, "available": available})
}
func (s *service) upsertStock(w http.ResponseWriter, r *http.Request) {
	role := r.Header.Get("X-Principal-Role")
	if role != "ADMIN" && role != "SUPER_ADMIN" {
		httpx.Error(w, 403, "administrator role is required")
		return
	}
	var q stockRequest
	onHand, valid := q.onHand()
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		valid = false
	} else {
		onHand, valid = q.onHand()
	}
	if !valid || q.ProductID == "" || len(q.ProductID) > 160 {
		httpx.Error(w, 400, "productId and an onHandQuantity between 0 and 1000000 are required")
		return
	}
	result, status, message := setOnHand(r.Context(), s.db, q.ProductID, onHand)
	if message != "" {
		httpx.Error(w, status, message)
		return
	}
	httpx.JSON(w, status, result)
}

// internalAuthorized checks the service-to-service secret. Internal routes are
// not exposed by the gateway; the secret stops other network peers.
func internalAuthorized(r *http.Request) bool {
	secret := os.Getenv("AUTH_GATEWAY_SECRET")
	return secret != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Gateway-Auth")), []byte(secret)) == 1
}

// internalStock reports on-hand availability for one product to the catalog
// service, which has already verified that the caller owns the listing.
func (s *service) internalStock(w http.ResponseWriter, r *http.Request) {
	if !internalAuthorized(r) {
		httpx.Error(w, http.StatusForbidden, "internal authorization required")
		return
	}
	productID := strings.TrimSpace(r.PathValue("productId"))
	var onHand, reserved, available int
	err := s.db.QueryRow(r.Context(), `SELECT on_hand,reserved,available_quantity FROM stock WHERE product_id=$1`, productID).
		Scan(&onHand, &reserved, &available)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.JSON(w, http.StatusOK, map[string]any{"productId": productID, "onHandQuantity": 0, "reservedQuantity": 0,
			"availableQuantity": 0, "tracked": false})
		return
	}
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read stock")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"productId": productID, "onHandQuantity": onHand, "reservedQuantity": reserved,
		"availableQuantity": available, "tracked": true})
}

// internalSetStock sets sellable quantity on behalf of a verified seller.
func (s *service) internalSetStock(w http.ResponseWriter, r *http.Request) {
	if !internalAuthorized(r) {
		httpx.Error(w, http.StatusForbidden, "internal authorization required")
		return
	}
	productID := strings.TrimSpace(r.PathValue("productId"))
	var q stockRequest
	onHand, valid := 0, false
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q); err == nil {
		onHand, valid = q.onHand()
	}
	if !valid || productID == "" || len(productID) > 160 {
		httpx.Error(w, http.StatusBadRequest, "an onHandQuantity between 0 and 1000000 is required")
		return
	}
	result, status, message := setOnHand(r.Context(), s.db, productID, onHand)
	if message != "" {
		httpx.Error(w, status, message)
		return
	}
	httpx.JSON(w, status, result)
}

func (s *service) listStockAlerts(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, http.StatusUnauthorized, "authenticated customer is required")
		return
	}
	rows, err := s.db.Query(r.Context(),
		`SELECT product_id,status,created_at,notified_at FROM stock_alerts
		 WHERE customer_id=$1 ORDER BY created_at DESC LIMIT $2`,
		customerID, maxStockAlertsPerCustomer)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read stock alerts")
		return
	}
	defer rows.Close()
	items := make([]stockAlert, 0)
	for rows.Next() {
		var item stockAlert
		if err := rows.Scan(&item.ProductID, &item.Status, &item.CreatedAt, &item.NotifiedAt); err != nil {
			httpx.Error(w, http.StatusServiceUnavailable, "could not read stock alerts")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read stock alerts")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}
func (s *service) createStockAlert(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, http.StatusUnauthorized, "authenticated customer is required")
		return
	}
	recipient := strings.TrimSpace(r.Header.Get("X-Customer-Email"))
	if !validStockAlertRecipient(recipient) {
		httpx.Error(w, http.StatusUnauthorized, "verified customer email is required")
		return
	}
	var req stockAlertRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !validStockAlertRequest(req) {
		httpx.Error(w, http.StatusBadRequest, "a valid product ID is required")
		return
	}
	req.ProductID = strings.TrimSpace(req.ProductID)
	req.ProductName = cleanProductName(req.ProductName)
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "stock alert service is unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	if _, err := tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtext($1))`, customerID); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "stock alert service is unavailable")
		return
	}
	var available bool
	if err := tx.QueryRow(r.Context(),
		`SELECT COALESCE((SELECT available_quantity > 0 FROM stock WHERE product_id=$1),false)`,
		req.ProductID).Scan(&available); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read stock availability")
		return
	}
	if available {
		httpx.Error(w, http.StatusConflict, "this product is already in stock")
		return
	}
	var activeCount int
	if err := tx.QueryRow(r.Context(),
		`SELECT count(*) FROM stock_alerts WHERE customer_id=$1 AND status='ACTIVE' AND product_id<>$2`,
		customerID, req.ProductID).Scan(&activeCount); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read stock alerts")
		return
	}
	if activeCount >= maxStockAlertsPerCustomer {
		httpx.Error(w, http.StatusConflict, "the maximum number of active stock alerts has been reached")
		return
	}
	var createdAt time.Time
	err = tx.QueryRow(r.Context(), `
		INSERT INTO stock_alerts(customer_id,product_id,recipient_email,product_name,status,created_at,notified_at)
		VALUES($1,$2,$3,$4,'ACTIVE',now(),NULL)
		ON CONFLICT(customer_id,product_id) DO UPDATE SET
			recipient_email=EXCLUDED.recipient_email,product_name=EXCLUDED.product_name,
			status='ACTIVE',created_at=now(),notified_at=NULL
		RETURNING created_at`, customerID, req.ProductID, recipient, req.ProductName).Scan(&createdAt)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not save stock alert")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not save stock alert")
		return
	}
	httpx.JSON(w, http.StatusCreated, stockAlert{ProductID: req.ProductID, Status: "ACTIVE", CreatedAt: createdAt})
}
func (s *service) deleteStockAlert(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, http.StatusUnauthorized, "authenticated customer is required")
		return
	}
	productID := strings.TrimSpace(r.PathValue("productId"))
	if productID == "" || len(productID) > 160 {
		httpx.Error(w, http.StatusBadRequest, "a valid product ID is required")
		return
	}
	if _, err := s.db.Exec(r.Context(), `DELETE FROM stock_alerts WHERE customer_id=$1 AND product_id=$2`, customerID, productID); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not remove stock alert")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func validStockAlertRequest(req stockAlertRequest) bool {
	productID := strings.TrimSpace(req.ProductID)
	return productID != "" && len(productID) <= 160
}

// cleanProductName keeps a product name to one line of at most 200 characters.
func cleanProductName(name string) string {
	name = strings.Join(strings.Fields(name), " ")
	if runes := []rune(name); len(runes) > 200 {
		name = string(runes[:200])
	}
	return name
}

// stockAlertEmail names the product and links to it, so the shopper can buy
// it in one tap; without a name it falls back to a general message.
func stockAlertEmail(productID, productName, publicURL string) (string, string) {
	link := strings.TrimRight(publicURL, "/") + "/products/" + url.PathEscape(productID)
	const footer = "\n\nSasia mund të jetë e kufizuar. Ky njoftim dërgohet vetëm një herë."
	if productName == "" {
		return "Produkti yt është kthyer në stok | Pantreg",
			"Produkti për të cilin kërkove njoftim është sërish në stok:\n" + link + footer
	}
	return productName + " është sërish në stok | Pantreg",
		productName + " është sërish në stok:\n" + link + footer
}

func validStockAlertRecipient(recipient string) bool {
	address, err := mail.ParseAddress(recipient)
	return err == nil && address.Address == recipient
}

func (s *service) dispatchStockAlerts(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		processed, err := s.queueAvailableStockAlerts(ctx)
		if err != nil && ctx.Err() == nil {
			slog.Error("stock alert dispatch failed", "error", err)
		}
		if err == nil && processed == stockAlertBatchSize {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *service) queueAvailableStockAlerts(ctx context.Context) (int, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `
		SELECT a.customer_id,a.product_id,a.recipient_email,a.product_name
		FROM stock_alerts a JOIN stock s ON s.product_id=a.product_id
		WHERE a.status='ACTIVE' AND s.available_quantity>0
		ORDER BY a.created_at
		FOR UPDATE OF a SKIP LOCKED
		LIMIT $1`, stockAlertBatchSize)
	if err != nil {
		return 0, err
	}
	type recipient struct {
		customerID, productID, email, productName string
	}
	recipients := make([]recipient, 0, stockAlertBatchSize)
	for rows.Next() {
		var item recipient
		if err := rows.Scan(&item.customerID, &item.productID, &item.email, &item.productName); err != nil {
			rows.Close()
			return 0, err
		}
		recipients = append(recipients, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	for _, item := range recipients {
		now := time.Now().UTC()
		subject, body := stockAlertEmail(item.productID, item.productName, os.Getenv("APP_PUBLIC_URL"))
		event := contracts.NewEvent(ctx, contracts.EmailRequested, "inventory", "stock-alert",
			item.productID, ids.New(), "", contracts.EmailRequestedData{
				Recipient: item.email,
				Subject:   subject,
				Body:      body,
			}, now)
		payload, err := json.Marshal(event)
		if err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)`,
			event.ID, "commerce.notifications.v1", event.Key, payload, event.OccurredAt); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx,
			`UPDATE stock_alerts SET status='NOTIFIED',notified_at=$3
			 WHERE customer_id=$1 AND product_id=$2 AND status='ACTIVE'`,
			item.customerID, item.productID, now); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return len(recipients), nil
}

// reserveLinesForOrder locks every required stock row before changing any
// quantity. This makes a multi-line order all-or-nothing: an unavailable line
// cannot leave stock for earlier lines reserved.
func (s *service) reserveLinesForOrder(ctx context.Context, orderID string, lines []request, correlationID string) (string, bool, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return "", false, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, orderID); err != nil {
		return "", false, err
	}
	var existing string
	if err = tx.QueryRow(ctx, `SELECT id FROM reservations WHERE order_id=$1 ORDER BY id LIMIT 1`, orderID).Scan(&existing); err == nil {
		return existing, true, tx.Commit(ctx)
	}
	if len(lines) == 0 {
		return "", false, errors.New("at least one reservation line is required")
	}
	lines = append([]request(nil), lines...)
	sort.Slice(lines, func(i, j int) bool { return lines[i].ProductID < lines[j].ProductID })
	seen := map[string]bool{}
	for _, line := range lines {
		if line.ProductID == "" || line.Quantity < 1 || seen[line.ProductID] {
			return "", false, errors.New("reservation lines must be unique and valid")
		}
		seen[line.ProductID] = true
		var available int
		err = tx.QueryRow(ctx, `SELECT available_quantity FROM stock WHERE product_id=$1 FOR UPDATE`, line.ProductID).Scan(&available)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			// A database failure is not "out of stock": retry the event.
			return "", false, err
		}
		if err != nil || available < line.Quantity {
			event := contracts.NewEvent(ctx, contracts.InventoryReservationFailed, "inventory", "order", orderID, correlationID, "", contracts.ReservationData{OrderID: orderID, ProductID: line.ProductID, Quantity: line.Quantity, Reason: "INSUFFICIENT_STOCK"}, time.Now().UTC())
			payload, _ := json.Marshal(event)
			if _, err = tx.Exec(ctx, `INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)`, event.ID, "commerce.inventory.v1", event.Key, payload, event.OccurredAt); err != nil {
				return "", false, err
			}
			return "", false, tx.Commit(ctx)
		}
	}
	id := ids.New()
	for _, line := range lines {
		if _, err = tx.Exec(ctx, `UPDATE stock SET reserved=reserved+$2,updated_at=now() WHERE product_id=$1`, line.ProductID, line.Quantity); err != nil {
			return "", false, err
		}
		reservationID := id
		if line != lines[0] {
			reservationID = ids.New()
		}
		if _, err = tx.Exec(ctx, `INSERT INTO reservations(id,order_id,product_id,quantity,status,expires_at) VALUES($1,$2,$3,$4,'ACTIVE',$5)`, reservationID, orderID, line.ProductID, line.Quantity, time.Now().Add(paymentWindow)); err != nil {
			return "", false, err
		}
	}
	first := lines[0]
	event := contracts.NewEvent(ctx, contracts.InventoryReservationMade, "inventory", "order", orderID, correlationID, "", contracts.ReservationData{ReservationID: id, OrderID: orderID, ProductID: first.ProductID, Quantity: first.Quantity}, time.Now().UTC())
	payload, _ := json.Marshal(event)
	if _, err = tx.Exec(ctx, `INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)`, event.ID, "commerce.inventory.v1", event.Key, payload, event.OccurredAt); err != nil {
		return "", false, err
	}
	return id, true, tx.Commit(ctx)
}

func consumeOrderPlaced(ctx context.Context, s *service, brokers []string) {
	if err := eventbus.Consume(ctx, brokers, "commerce.orders.v1", "inventory-reservation-v1", func(ctx context.Context, raw []byte) error {
		var envelope contracts.Event[json.RawMessage]
		if err := json.Unmarshal(raw, &envelope); err != nil {
			return err
		}
		switch envelope.Type {
		case contracts.OrderPlaced:
			var event contracts.Event[contracts.OrderPlacedData]
			if err := json.Unmarshal(raw, &event); err != nil {
				return err
			}
			lines := event.Data.Lines
			if len(lines) == 0 {
				lines = []contracts.OrderLineData{{ProductID: event.Data.ProductID, Quantity: event.Data.Quantity}}
			}
			requests := make([]request, 0, len(lines))
			for _, line := range lines {
				requests = append(requests, request{OrderID: event.Data.OrderID, ProductID: line.ProductID, Quantity: line.Quantity})
			}
			_, _, err := s.reserveLinesForOrder(ctx, event.Data.OrderID, requests, event.CorrelationID)
			return err
		case contracts.OrderCancelled:
			var event contracts.Event[contracts.OrderCancelledData]
			if err := json.Unmarshal(raw, &event); err != nil {
				return err
			}
			return s.releaseForCancelledOrder(ctx, event.ID, event.Data.OrderID)
		case contracts.OrderFailed:
			var event contracts.Event[contracts.OrderFailedData]
			if err := json.Unmarshal(raw, &event); err != nil {
				return err
			}
			return s.releaseForCancelledOrder(ctx, event.ID, event.Data.OrderID)
		default:
			return nil
		}
	}); err != nil {
		slog.Error("order consumer stopped", "error", err)
	}
}

func consumePaymentCaptured(ctx context.Context, s *service, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.payments.v1", "inventory-payment-confirmation-v1",
		func(ctx context.Context, raw []byte) error {
			var envelope contracts.Event[json.RawMessage]
			if err := json.Unmarshal(raw, &envelope); err != nil {
				return err
			}
			// A capture, or a cash-on-delivery authorization, turns the
			// temporary hold into a confirmed allocation that never expires.
			if envelope.Type != contracts.PaymentCaptured && envelope.Type != contracts.PaymentAuthorized {
				return nil
			}
			var event contracts.Event[contracts.PaymentCapturedData]
			if err := json.Unmarshal(raw, &event); err != nil {
				return err
			}
			if event.Data.OrderID == "" {
				return eventbus.Permanent(errors.New("captured payment must include an order ID"))
			}
			tx, err := s.db.Begin(ctx)
			if err != nil {
				return err
			}
			defer tx.Rollback(ctx)
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, event.Data.OrderID); err != nil {
				return err
			}
			tag, err := tx.Exec(ctx, `INSERT INTO processed_events(event_id) VALUES($1) ON CONFLICT DO NOTHING`, event.ID)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return tx.Commit(ctx)
			}
			rows, err := tx.Query(ctx, `SELECT id,product_id,quantity,status,expires_at
				FROM reservations WHERE order_id=$1 ORDER BY product_id FOR UPDATE`, event.Data.OrderID)
			if err != nil {
				return err
			}
			type reservation struct {
				id, productID, status string
				quantity              int
				expiresAt             time.Time
			}
			reservations := make([]reservation, 0)
			for rows.Next() {
				var item reservation
				if err := rows.Scan(&item.id, &item.productID, &item.quantity, &item.status, &item.expiresAt); err != nil {
					rows.Close()
					return err
				}
				reservations = append(reservations, item)
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return err
			}
			rows.Close()

			confirmation := contracts.InventoryReservationConfirmed
			data := contracts.ReservationData{OrderID: event.Data.OrderID}
			if len(reservations) == 0 {
				confirmation = contracts.InventoryReservationConfirmationFailed
				data.Reason = "RESERVATION_NOT_FOUND"
			} else {
				allActive, allConfirmed := true, true
				hasExpired := false
				for _, item := range reservations {
					allActive = allActive && item.status == "ACTIVE"
					// Cash on delivery is captured after dispatch, when the holds
					// are already FULFILLED; both states mean the stock is committed.
					allConfirmed = allConfirmed && (item.status == "CONFIRMED" || item.status == "FULFILLED")
					if item.status == "ACTIVE" {
						hasExpired = hasExpired || !item.expiresAt.After(time.Now())
					}
				}
				switch {
				case allActive && !hasExpired:
					if _, err := tx.Exec(ctx, `UPDATE reservations SET status='CONFIRMED'
						WHERE order_id=$1 AND status='ACTIVE'`, event.Data.OrderID); err != nil {
						return err
					}
				case allConfirmed:
				default:
					confirmation = contracts.InventoryReservationConfirmationFailed
					if hasExpired {
						data.Reason = "RESERVATION_EXPIRED"
						data.ReservationIDs = make([]string, 0, len(reservations))
						released, err := tx.Query(ctx, `UPDATE reservations SET status='EXPIRED'
							WHERE order_id=$1 AND status IN ('ACTIVE','CONFIRMED')
							RETURNING id,product_id,quantity`, event.Data.OrderID)
						if err != nil {
							return err
						}
						data.ReservationIDs, err = restoreReleasedReservations(ctx, tx, released)
						if err != nil {
							return err
						}
						if len(data.ReservationIDs) > 0 {
							if err := enqueueReservationEvent(ctx, tx, contracts.InventoryReservationExpired,
								event.Data.OrderID, event.CorrelationID, data); err != nil {
								return err
							}
						}
					} else {
						data.Reason = "RESERVATION_STATE_CONFLICT"
						released, err := tx.Query(ctx, `UPDATE reservations SET status='RELEASED'
							WHERE order_id=$1 AND status IN ('ACTIVE','CONFIRMED')
							RETURNING id,product_id,quantity`, event.Data.OrderID)
						if err != nil {
							return err
						}
						if _, err := restoreReleasedReservations(ctx, tx, released); err != nil {
							return err
						}
					}
				}
			}
			if err := enqueueReservationEvent(ctx, tx, confirmation, event.Data.OrderID, event.CorrelationID, data); err != nil {
				return err
			}
			return tx.Commit(ctx)
		})
	if err != nil {
		slog.Error("payment capture consumer stopped", "error", err)
	}
}

func enqueueReservationEvent(ctx context.Context, tx pgx.Tx, eventType, orderID, correlationID string, data contracts.ReservationData) error {
	event := contracts.NewEvent(ctx, eventType, "inventory", "order", orderID, correlationID, "", data, time.Now().UTC())
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)`,
		event.ID, "commerce.inventory.v1", event.Key, payload, event.OccurredAt)
	return err
}

func restoreReleasedReservations(ctx context.Context, tx pgx.Tx, rows pgx.Rows) ([]string, error) {
	type releasedReservation struct {
		id, productID string
		quantity      int
	}
	released := make([]releasedReservation, 0)
	for rows.Next() {
		var item releasedReservation
		if err := rows.Scan(&item.id, &item.productID, &item.quantity); err != nil {
			rows.Close()
			return nil, err
		}
		released = append(released, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	ids := make([]string, 0, len(released))
	for _, item := range released {
		tag, err := tx.Exec(ctx, `UPDATE stock SET reserved=GREATEST(reserved-$2,0),updated_at=now()
			WHERE product_id=$1`, item.productID, item.quantity)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, eventbus.Permanent(errors.New("released reservation has no stock row"))
		}
		ids = append(ids, item.id)
	}
	return ids, nil
}

func (s *service) releaseForCancelledOrder(ctx context.Context, eventID, orderID string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, orderID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, "INSERT INTO processed_events(event_id) VALUES($1) ON CONFLICT DO NOTHING", eventID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return tx.Commit(ctx)
	}
	// A cash-on-delivery authorization can confirm the hold just before the
	// customer's cancellation arrives; the order is still cancelled, so a
	// CONFIRMED hold is released too. FULFILLED (shipped) stock is not.
	rows, err := tx.Query(ctx, "UPDATE reservations SET status='RELEASED' WHERE order_id=$1 AND status IN ('ACTIVE','CONFIRMED') RETURNING id,product_id,quantity", orderID)
	if err != nil {
		return err
	}
	if _, err := restoreReleasedReservations(ctx, tx, rows); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func expireReservations(ctx context.Context, s *service) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := expireReservationBatch(ctx, s); err != nil {
				slog.Error("reservation expiry failed", "error", err)
			}
		}
	}
}

func expireReservationBatch(ctx context.Context, s *service) error {
	batchCtx, cancel := reservationExpiryContext(ctx)
	defer cancel()
	tx, err := s.db.Begin(batchCtx)
	if err != nil {
		return err
	}
	defer tx.Rollback(batchCtx)
	rows, err := tx.Query(batchCtx, `SELECT DISTINCT order_id FROM reservations
		WHERE status='ACTIVE' AND expires_at<=now()
		ORDER BY order_id LIMIT 100`)
	if err != nil {
		return err
	}
	orderIDs := make([]string, 0)
	for rows.Next() {
		var orderID string
		if err := rows.Scan(&orderID); err != nil {
			rows.Close()
			return err
		}
		orderIDs = append(orderIDs, orderID)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, orderID := range orderIDs {
		if _, err := tx.Exec(batchCtx, `SELECT pg_advisory_xact_lock(hashtext($1))`, orderID); err != nil {
			return err
		}
		activeRows, err := tx.Query(batchCtx, `SELECT id,product_id,quantity,expires_at
			FROM reservations WHERE order_id=$1 AND status='ACTIVE' ORDER BY product_id FOR UPDATE`, orderID)
		if err != nil {
			return err
		}
		type activeReservation struct {
			id, productID string
			quantity      int
			expiresAt     time.Time
		}
		active := make([]activeReservation, 0)
		hasExpired := false
		for activeRows.Next() {
			var item activeReservation
			if err := activeRows.Scan(&item.id, &item.productID, &item.quantity, &item.expiresAt); err != nil {
				activeRows.Close()
				return err
			}
			active = append(active, item)
			hasExpired = hasExpired || !item.expiresAt.After(time.Now())
		}
		if err := activeRows.Err(); err != nil {
			activeRows.Close()
			return err
		}
		activeRows.Close()
		if !hasExpired {
			continue
		}

		updatedRows, err := tx.Query(batchCtx, `UPDATE reservations SET status='EXPIRED'
			WHERE order_id=$1 AND status IN ('ACTIVE','CONFIRMED') RETURNING id,product_id,quantity`, orderID)
		if err != nil {
			return err
		}
		data := contracts.ReservationData{OrderID: orderID, Reason: "RESERVATION_EXPIRED"}
		data.ReservationIDs, err = restoreReleasedReservations(batchCtx, tx, updatedRows)
		if err != nil {
			return err
		}
		if len(data.ReservationIDs) == 0 {
			continue
		}
		if err = enqueueReservationEvent(batchCtx, tx, contracts.InventoryReservationExpired,
			orderID, orderID, data); err != nil {
			return err
		}
	}
	return tx.Commit(batchCtx)
}

// consumeFulfilment commits stock when a seller shipment is dispatched: the
// units leave the warehouse, so on_hand and reserved both drop.
func consumeFulfilment(ctx context.Context, s *service, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.fulfilment.v1", "inventory-dispatch-v1", func(ctx context.Context, raw []byte) error {
		var envelope contracts.Event[json.RawMessage]
		if err := json.Unmarshal(raw, &envelope); err != nil {
			return err
		}
		switch envelope.Type {
		case contracts.FulfilmentUpdated:
			var event contracts.Event[contracts.FulfilmentData]
			if err := json.Unmarshal(raw, &event); err != nil {
				return err
			}
			if event.Data.Status != "DISPATCHED" || event.Data.OrderID == "" {
				return nil
			}
			return s.commitDispatched(ctx, event.ID, event.Data)
		case contracts.ReturnReceived:
			var event contracts.Event[contracts.ReturnReceivedData]
			if err := json.Unmarshal(raw, &event); err != nil {
				return err
			}
			return s.restockReturn(ctx, event.ID, event.Data)
		default:
			return nil
		}
	})
	if err != nil {
		slog.Error("fulfilment consumer stopped", "error", err)
	}
}

func (s *service) commitDispatched(ctx context.Context, eventID string, data contracts.FulfilmentData) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `INSERT INTO processed_events(event_id) VALUES($1) ON CONFLICT DO NOTHING`, eventID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return tx.Commit(ctx)
	}
	products := make([]string, 0, len(data.Lines))
	for _, line := range data.Lines {
		products = append(products, line.ProductID)
	}
	rows, err := tx.Query(ctx, `UPDATE reservations SET status='FULFILLED'
		WHERE order_id=$1 AND status='CONFIRMED' AND (cardinality($2::text[])=0 OR product_id=ANY($2))
		RETURNING product_id,quantity`, data.OrderID, products)
	if err != nil {
		return err
	}
	type dispatched struct {
		productID string
		quantity  int
	}
	items := []dispatched{}
	for rows.Next() {
		var item dispatched
		if err := rows.Scan(&item.productID, &item.quantity); err != nil {
			rows.Close()
			return err
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, item := range items {
		if _, err := tx.Exec(ctx, `UPDATE stock SET on_hand=on_hand-$2,reserved=reserved-$2,updated_at=now()
			WHERE product_id=$1`, item.productID, item.quantity); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// restockReturn puts resaleable returned units back on hand.
func (s *service) restockReturn(ctx context.Context, eventID string, data contracts.ReturnReceivedData) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `INSERT INTO processed_events(event_id) VALUES($1) ON CONFLICT DO NOTHING`, eventID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 || !data.Restock {
		return tx.Commit(ctx)
	}
	for _, line := range data.Lines {
		if line.ProductID == "" || line.Quantity < 1 {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO stock(product_id,on_hand,reserved) VALUES($1,$2,0)
			ON CONFLICT(product_id) DO UPDATE SET on_hand=stock.on_hand+EXCLUDED.on_hand,updated_at=now()`,
			line.ProductID, line.Quantity); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// consumeFraudDecisions keeps stock held while an order waits for a human
// fraud review, then returns it to the normal payment window once allowed.
func consumeFraudDecisions(ctx context.Context, s *service, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.fraud.v1", "inventory-fraud-hold-v1", func(ctx context.Context, raw []byte) error {
		var event contracts.Event[contracts.FraudAssessmentData]
		if err := json.Unmarshal(raw, &event); err != nil {
			return err
		}
		if event.Type != contracts.FraudAssessmentCompleted || event.Data.OrderID == "" {
			return nil
		}
		var hold time.Duration
		switch event.Data.Decision {
		case "REVIEW":
			hold = reviewHold()
		case "ALLOW":
			hold = paymentWindow
		default:
			return nil
		}
		_, err := s.db.Exec(ctx, `UPDATE reservations SET expires_at=now()+($2::bigint * interval '1 second')
			WHERE order_id=$1 AND status='ACTIVE'`, event.Data.OrderID, int64(hold/time.Second))
		return err
	})
	if err != nil {
		slog.Error("fraud decision consumer stopped", "error", err)
	}
}

// paymentWindow is how long stock is held for an unpaid order.
const paymentWindow = 15 * time.Minute

// reviewHold is how long stock stays held while fraud review is pending
// (INVENTORY_REVIEW_HOLD_HOURS, default 24).
func reviewHold() time.Duration {
	hours, err := strconv.Atoi(os.Getenv("INVENTORY_REVIEW_HOLD_HOURS"))
	if err != nil || hours < 1 || hours > 168 {
		hours = 24
	}
	return time.Duration(hours) * time.Hour
}

func relay(ctx context.Context, db *pgxpool.Pool, brokers []string) {
	eventbus.RunOutboxRelay(ctx, db, brokers)
}
