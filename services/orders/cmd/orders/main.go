package main

import (
	"context"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/dbx"
	"github.com/shopclass/commerce/platform/eventbus"
	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/ids"
	"github.com/shopclass/commerce/platform/migrate"
	"github.com/shopclass/commerce/platform/ordertracking"
	"github.com/shopclass/commerce/platform/principal"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

//go:embed migrations/*.sql
var migrations embed.FS

type order struct {
	ID            string                        `json:"id"`
	CheckoutID    string                        `json:"checkoutId,omitempty"`
	CustomerID    string                        `json:"customerId,omitempty"`
	PaymentMethod string                        `json:"paymentMethod,omitempty"`
	Status        string                        `json:"status"`
	TotalMinor    int64                         `json:"totalMinor"`
	Currency      string                        `json:"currency"`
	Breakdown     *contracts.PriceBreakdownData `json:"breakdown,omitempty"`
	CreatedAt     time.Time                     `json:"createdAt"`
	Lines         []orderLine                   `json:"lines"`
}

// orderLine is what the customer bought, as recorded when the order was
// placed (name and price are snapshots, not the current catalogue values).
type orderLine struct {
	ProductID      string `json:"productId"`
	Name           string `json:"name"`
	Quantity       int    `json:"quantity"`
	UnitPriceMinor int64  `json:"unitPriceMinor"`
	MerchantName   string `json:"merchantName,omitempty"`
}

// attachLines loads the lines of all given orders in one query.
func (a *app) attachLines(ctx context.Context, orders []order) error {
	if len(orders) == 0 {
		return nil
	}
	ids := make([]string, len(orders))
	index := make(map[string]int, len(orders))
	for i := range orders {
		ids[i] = orders[i].ID
		index[orders[i].ID] = i
		orders[i].Lines = []orderLine{}
	}
	rows, err := a.db.Query(ctx, `SELECT order_id,product_id,product_name,quantity,unit_price_minor,COALESCE(merchant_name,'')
		FROM order_lines WHERE order_id = ANY($1) ORDER BY order_id, product_name, product_id`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var orderID string
		var line orderLine
		if err := rows.Scan(&orderID, &line.ProductID, &line.Name, &line.Quantity, &line.UnitPriceMinor, &line.MerchantName); err != nil {
			return err
		}
		if i, ok := index[orderID]; ok {
			orders[i].Lines = append(orders[i].Lines, line)
		}
	}
	return rows.Err()
}

const orderColumns = "id,COALESCE(checkout_id,''),customer_id,payment_method,status,total_minor,currency,breakdown,created_at"

func scanOrder(row interface{ Scan(...any) error }) (order, error) {
	var o order
	var breakdown []byte
	err := row.Scan(&o.ID, &o.CheckoutID, &o.CustomerID, &o.PaymentMethod, &o.Status, &o.TotalMinor, &o.Currency, &breakdown, &o.CreatedAt)
	if err == nil && len(breakdown) > 0 {
		o.Breakdown = &contracts.PriceBreakdownData{}
		err = json.Unmarshal(breakdown, o.Breakdown)
	}
	return o, err
}

type app struct{ db *pgxpool.Pool }

func main() {
	httpx.RefuseDevelopmentSecrets()
	ctx, stop := httpx.NewSignalContext()
	defer stop()
	db := connect(ctx, env("DATABASE_URL"))
	defer db.Close()
	if err := migrate.Apply(ctx, db, migrations, "migrations"); err != nil {
		log.Fatal(err)
	}
	a := &app{db}
	b := strings.Split(env("KAFKA_BOOTSTRAP_SERVERS"), ",")
	go relay(ctx, db, b)
	go consumeReservations(ctx, a, b)
	go consumePayments(ctx, a, b)
	go consumeCheckouts(ctx, a, b)
	go consumeFraudAssessments(ctx, a, b)
	m := http.NewServeMux()
	m.HandleFunc("GET /healthz", a.health)
	m.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) { httpx.JSON(w, 200, map[string]string{"status": "ok"}) })
	m.HandleFunc("GET /readyz", a.health)
	m.HandleFunc("GET /v1/orders", a.list)
	m.HandleFunc("GET /v1/orders/{id}", a.get)
	m.HandleFunc("GET /v1/order-tracking", a.track)
	m.HandleFunc("POST /v1/orders/{id}/cancel", a.cancel)
	m.HandleFunc("GET /v1/admin/orders", a.adminOrders)
	m.HandleFunc("GET /v1/admin/orders/summary", a.adminOrderSummary)
	m.HandleFunc("GET /v1/admin/orders/{id}", a.adminOrder)
	if err := httpx.Serve(ctx, httpx.NewServer(":8083", httpx.Correlation(principal.Protect(httpx.WithServiceMetrics(m, os.Getenv("METRICS_TOKEN"), db,
		// Only orders still moving are counted: completed outcomes (PAID, FAILED,
		// CANCELLED, REFUNDED) grow forever, so counting them read the whole
		// table on every scrape. Their rates are the *_last_hour gauges.
		httpx.Gauge{Name: "orders_open_by_status", Help: "Orders per status that is not final yet.", Label: "status",
			Query: `SELECT status, count(*)::float8 FROM orders
				WHERE status IN ('PENDING_INVENTORY','PENDING_FRAUD_REVIEW','PENDING_PAYMENT','PENDING_FINANCE_APPROVAL','CONFIRMED','REFUND_REQUESTED')
				GROUP BY status`},
		httpx.Gauge{Name: "orders_oldest_in_progress_seconds", Help: "Age of the oldest order still awaiting inventory, fraud or payment.",
			Query: `SELECT '', COALESCE(EXTRACT(EPOCH FROM now()-min(created_at)),0)::float8 FROM orders
				WHERE status IN ('PENDING_INVENTORY','PENDING_FRAUD_REVIEW','PENDING_PAYMENT')`},
		httpx.Gauge{Name: "orders_failed_last_hour", Help: "Orders that failed in the last hour.",
			Query: `SELECT '', count(*)::float8 FROM orders WHERE status='FAILED' AND updated_at > now()-interval '1 hour'`},
		httpx.Gauge{Name: "orders_created_last_hour", Help: "Orders created in the last hour.",
			Query: `SELECT '', count(*)::float8 FROM orders WHERE created_at > now()-interval '1 hour'`},
	))))); err != nil {
		log.Fatal(err)
	}
}
func env(k string) string {
	v := os.Getenv(k)
	if v == "" {
		log.Fatalf("%s is required", k)
	}
	return v
}
func connect(c context.Context, u string) *pgxpool.Pool {
	p, e := dbx.NewPool(c, u)
	if e != nil {
		log.Fatal(e)
	}
	if e = dbx.Ping(c, p); e != nil {
		log.Fatal(e)
	}
	return p
}
func (a *app) health(w http.ResponseWriter, r *http.Request) {
	if dbx.Ping(r.Context(), a.db) != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	httpx.JSON(w, 200, map[string]string{"status": "ok"})
}

// track returns one order to whoever holds a valid tracking link (sent in
// the order emails), without an account: guests have no other way to follow
// an order from another device. Read-only; the customer ID is left out. An
// invalid, expired or unknown link is a plain 404, and the endpoint answers
// 404 when ORDER_TRACKING_SECRET is not configured.
func (a *app) track(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	secret := ordertracking.Secret()
	orderID, ok := ordertracking.Verify(secret, r.URL.Query().Get("t"), time.Now())
	if !ok {
		httpx.Error(w, 404, "tracking link is invalid or has expired")
		return
	}
	o, err := scanOrder(a.db.QueryRow(r.Context(), "SELECT "+orderColumns+" FROM orders WHERE id=$1", orderID))
	if err != nil {
		status, message := orderLookupError(err)
		httpx.Error(w, status, message)
		return
	}
	single := []order{o}
	if err := a.attachLines(r.Context(), single); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	single[0].CustomerID = ""
	httpx.JSON(w, 200, single[0])
}

func (a *app) get(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, 401, "authenticated customer is required")
		return
	}
	o, err := scanOrder(a.db.QueryRow(r.Context(), "SELECT "+orderColumns+" FROM orders WHERE id=$1", r.PathValue("id")))
	if err != nil {
		status, message := orderLookupError(err)
		httpx.Error(w, status, message)
		return
	}
	if o.CustomerID != customerID {
		httpx.Error(w, 404, "order not found")
		return
	}
	single := []order{o}
	if err := a.attachLines(r.Context(), single); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	httpx.JSON(w, 200, single[0])
}

func orderLookupError(err error) (int, string) {
	if errors.Is(err, pgx.ErrNoRows) {
		return http.StatusNotFound, "order not found"
	}
	return http.StatusServiceUnavailable, "database unavailable"
}

func (a *app) list(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, 401, "authenticated customer is required")
		return
	}
	cursorValue := r.URL.Query().Get("cursor")
	if cursorValue == "" {
		cursorValue = r.Header.Get("Cursor")
	}
	cursor, err := parseOrderCursor(cursorValue)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid pagination cursor")
		return
	}

	var rows pgx.Rows
	if cursor == nil {
		rows, err = a.db.Query(r.Context(),
			`SELECT `+orderColumns+` FROM orders WHERE customer_id=$1
			 ORDER BY created_at DESC,id DESC LIMIT 51`, customerID)
	} else {
		rows, err = a.db.Query(r.Context(),
			`SELECT `+orderColumns+` FROM orders WHERE customer_id=$1 AND (created_at,id) < ($2,$3)
			 ORDER BY created_at DESC,id DESC LIMIT 51`, customerID, cursor.CreatedAt, cursor.ID)
	}
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	defer rows.Close()
	orders := []order{}
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			httpx.Error(w, 500, "could not decode order")
			return
		}
		orders = append(orders, o)
		if len(orders) == 51 {
			break
		}
	}
	if err := rows.Err(); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	if len(orders) > 50 {
		last := orders[49]
		orders = orders[:50]
		w.Header().Set("X-Next-Cursor", encodeOrderCursor(last.CreatedAt, last.ID))
	}
	if err := a.attachLines(r.Context(), orders); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	httpx.JSON(w, 200, orders)
}

type orderCursor struct {
	CreatedAt time.Time
	ID        string
}

func encodeOrderCursor(createdAt time.Time, id string) string {
	payload := createdAt.UTC().Format(time.RFC3339Nano) + "\n" + id
	return base64.RawURLEncoding.EncodeToString([]byte(payload))
}

func parseOrderCursor(cursor string) (*orderCursor, error) {
	cursor = strings.TrimSpace(cursor)
	if cursor == "" {
		return nil, nil
	}
	payload, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return nil, err
	}
	parts := strings.SplitN(string(payload), "\n", 2)
	if len(parts) != 2 || parts[1] == "" || len(parts[1]) > 128 {
		return nil, errors.New("invalid cursor payload")
	}
	createdAt, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return nil, err
	}
	return &orderCursor{CreatedAt: createdAt, ID: parts[1]}, nil
}

// cancel applies the customer cancellation window at the order boundary. The
// gateway must populate X-Customer-ID from an authenticated session; this
// service must never trust a browser-supplied customer ID in the JSON body.
func (a *app) cancel(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, 401, "authenticated customer is required")
		return
	}
	orderID := r.PathValue("id")
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	defer tx.Rollback(r.Context())

	var o order
	if err = tx.QueryRow(r.Context(), "SELECT id,customer_id,payment_method,status FROM orders WHERE id=$1 FOR UPDATE", orderID).Scan(&o.ID, &o.CustomerID, &o.PaymentMethod, &o.Status); err != nil {
		status, message := orderLookupError(err)
		httpx.Error(w, status, message)
		return
	}
	if o.CustomerID != customerID {
		httpx.Error(w, 404, "order not found")
		return
	}
	if !canCustomerCancel(o.Status, o.PaymentMethod) {
		httpx.Error(w, 409, "order can no longer be cancelled; contact support")
		return
	}
	if _, err = tx.Exec(r.Context(), "UPDATE orders SET status='CANCELLED',updated_at=now() WHERE id=$1", o.ID); err != nil {
		httpx.Error(w, 500, "could not cancel order")
		return
	}
	event := contracts.NewEvent(r.Context(), contracts.OrderCancelled, "orders", "order", o.ID, httpx.CorrelationID(r), "", contracts.OrderCancelledData{OrderID: o.ID, CustomerID: o.CustomerID, Reason: "customer_cancelled"}, time.Now().UTC())
	payload, _ := json.Marshal(event)
	if _, err = tx.Exec(r.Context(), "INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)", event.ID, "commerce.orders.v1", o.ID, payload, event.OccurredAt); err != nil {
		httpx.Error(w, 500, "could not queue cancellation")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "could not commit cancellation")
		return
	}
	o.Status = "CANCELLED"
	httpx.JSON(w, 200, o)
}

func canCustomerCancel(status, paymentMethod string) bool {
	return status == "PENDING_INVENTORY" || status == "PENDING_FRAUD_REVIEW" || status == "PENDING_FINANCE_APPROVAL" ||
		(status == "PENDING_PAYMENT" && paymentMethod != "RAIFFEISEN")
}

func normalizedPaymentMethod(method string) string {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case "", "COD":
		return "COD"
	case "RAIFFEISEN":
		return "RAIFFEISEN"
	case "INSTALLMENT_NLB", "INSTALLMENT_RAIFFEISEN", "INSTALLMENT_TEB", "INSTALLMENT_PROCREDIT":
		return strings.ToUpper(strings.TrimSpace(method))
	default:
		return ""
	}
}
func reservationOrderTransition(current, eventType string) (string, bool) {
	switch eventType {
	case contracts.InventoryReservationMade:
		if current == "PENDING_INVENTORY" {
			return "PENDING_PAYMENT", true
		}
		if current == "PENDING_PAYMENT" || current == "CANCELLED" || current == "FAILED" || current == "PAID" {
			return current, true
		}
	case contracts.InventoryReservationFailed:
		if current == "PENDING_INVENTORY" {
			return "FAILED", true
		}
		if current == "CANCELLED" || current == "FAILED" || current == "PAID" {
			return current, true
		}
	case contracts.InventoryReservationExpired:
		if current == "PENDING_INVENTORY" || current == "PENDING_PAYMENT" {
			return "FAILED", true
		}
		if current == "CANCELLED" || current == "FAILED" || current == "PAID" {
			return current, true
		}
	}
	return "", false
}
func consumeReservations(ctx context.Context, a *app, brokers []string) {
	err := eventbus.ConsumeBatched(ctx, brokers, "commerce.inventory.v1", "orders-reservation-v1", a.db, a.handleReservation)
	if err != nil {
		log.Printf("inventory consumer stopped: %v", err)
	}
}

// handleReservation applies an inventory reservation event to its order.
func (a *app) handleReservation(ctx context.Context, raw []byte) error {
	var event contracts.Event[contracts.ReservationData]
	if err := json.Unmarshal(raw, &event); err != nil {
		return err
	}
	switch event.Type {
	case contracts.InventoryReservationMade, contracts.InventoryReservationFailed, contracts.InventoryReservationExpired,
		contracts.InventoryReservationConfirmed, contracts.InventoryReservationConfirmationFailed:
	default:
		return nil
	}
	tx, err := eventbus.Begin(ctx, a.db)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, "INSERT INTO processed_events(event_id) VALUES($1) ON CONFLICT DO NOTHING", event.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return tx.Commit(ctx)
	}
	var current, customerID, paymentID, providerReference, fraudDecision string
	var reservationConfirmed, inventoryReserved, paymentAuthorized bool
	if err := tx.QueryRow(ctx, `SELECT status,customer_id,reservation_confirmed,
		COALESCE(captured_payment_id,''),COALESCE(captured_provider_reference,''),
		fraud_decision,inventory_reserved,payment_authorized
		FROM orders WHERE id=$1 FOR UPDATE`, event.Data.OrderID).Scan(
		&current, &customerID, &reservationConfirmed, &paymentID, &providerReference,
		&fraudDecision, &inventoryReserved, &paymentAuthorized); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// Orders are committed before OrderPlaced is published, so an
			// inventory event for an unknown order can never become valid.
			// Retrying it would only block the partition and fill the DLQ.
			log.Printf("ignoring %s for unknown order %q", event.Type, event.Data.OrderID)
			return tx.Commit(ctx)
		}
		return err
	}
	if event.Type == contracts.InventoryReservationConfirmed {
		if _, err := tx.Exec(ctx, `UPDATE orders SET reservation_confirmed=TRUE,updated_at=now() WHERE id=$1`,
			event.Data.OrderID); err != nil {
			return err
		}
		if current == "PENDING_PAYMENT" && paymentID != "" {
			if err := markOrderPaid(ctx, tx, event.Data.OrderID, customerID, paymentID, providerReference, event.CorrelationID, event.ID); err != nil {
				return err
			}
		} else if current == "PENDING_PAYMENT" && paymentAuthorized {
			if err := confirmOrder(ctx, tx, event.Data.OrderID, event.CorrelationID, event.ID); err != nil {
				return err
			}
		}
		return tx.Commit(ctx)
	}

	if event.Type == contracts.InventoryReservationFailed ||
		event.Type == contracts.InventoryReservationExpired ||
		event.Type == contracts.InventoryReservationConfirmationFailed {
		if current == "PENDING_INVENTORY" || current == "PENDING_FRAUD_REVIEW" || current == "PENDING_PAYMENT" ||
			current == "PENDING_FINANCE_APPROVAL" || current == "PAID" {
			if paymentID != "" || current == "PAID" {
				if _, err := tx.Exec(ctx, `UPDATE orders SET status='REFUND_REQUESTED',updated_at=now() WHERE id=$1`,
					event.Data.OrderID); err != nil {
					return err
				}
				compensation := contracts.NewEvent(ctx, contracts.OrderPaymentCompensationRequired, "orders", "order",
					event.Data.OrderID, event.CorrelationID, event.ID,
					contracts.OrderPaymentCompensationRequiredData{
						OrderID: event.Data.OrderID, PaymentID: paymentID,
						ProviderReference: providerReference, Reason: reservationFailureReason(event),
					}, time.Now().UTC())
				if err := queueOrderEvent(ctx, tx, compensation); err != nil {
					return err
				}
			} else {
				if _, err := tx.Exec(ctx, `UPDATE orders SET status='FAILED',updated_at=now() WHERE id=$1`,
					event.Data.OrderID); err != nil {
					return err
				}
				failed := contracts.NewEvent(ctx, contracts.OrderFailed, "orders", "order",
					event.Data.OrderID, event.CorrelationID, event.ID,
					contracts.OrderFailedData{
						OrderID: event.Data.OrderID, CustomerID: customerID,
						Reason: reservationFailureReason(event),
					}, time.Now().UTC())
				if err := queueOrderEvent(ctx, tx, failed); err != nil {
					return err
				}
			}
		}
		return tx.Commit(ctx)
	}

	if event.Type == contracts.InventoryReservationMade {
		if current == "PENDING_INVENTORY" || current == "PENDING_FRAUD_REVIEW" {
			if !inventoryReserved {
				if _, err := tx.Exec(ctx, `UPDATE orders SET inventory_reserved=TRUE,updated_at=now() WHERE id=$1`,
					event.Data.OrderID); err != nil {
					return err
				}
			}
			if fraudDecision == "ALLOW" {
				if err := activateOrderPayment(ctx, tx, event.Data.OrderID, event.CorrelationID, event.ID); err != nil {
					return err
				}
			} else if fraudDecision == "REVIEW" {
				// Only a REVIEW decision means manual review. While the
				// automatic assessment is still PENDING the order stays
				// PENDING_INVENTORY; otherwise customers and the review
				// backlog would see every order that won this race as
				// "under fraud review".
				if _, err := tx.Exec(ctx, `UPDATE orders SET status='PENDING_FRAUD_REVIEW',updated_at=now() WHERE id=$1`,
					event.Data.OrderID); err != nil {
					return err
				}
			}
		}
		return tx.Commit(ctx)
	}

	next, allowed := reservationOrderTransition(current, event.Type)
	if !allowed {
		return eventbus.Permanent(errors.New("order is not awaiting inventory"))
	}
	if next != current {
		if _, err := tx.Exec(ctx, "UPDATE orders SET status=$2,updated_at=now() WHERE id=$1", event.Data.OrderID, next); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func reservationFailureReason(event contracts.Event[contracts.ReservationData]) string {
	if event.Data.Reason != "" {
		return strings.ToLower(strings.ReplaceAll(event.Data.Reason, "_", " "))
	}
	if event.Type == contracts.InventoryReservationExpired {
		return "inventory reservation expired"
	}
	if event.Type == contracts.InventoryReservationConfirmationFailed {
		return "payment arrived after inventory was no longer reserved"
	}
	return "insufficient inventory"
}

func activateOrderPayment(ctx context.Context, tx pgx.Tx, orderID, correlationID, causationID string) error {
	var paymentMethod string
	if err := tx.QueryRow(ctx, "SELECT payment_method FROM orders WHERE id=$1", orderID).Scan(&paymentMethod); err != nil {
		return err
	}
	if strings.HasPrefix(paymentMethod, "INSTALLMENT_") {
		_, err := tx.Exec(ctx, `UPDATE orders SET status='PENDING_FINANCE_APPROVAL',updated_at=now()
			WHERE id=$1 AND status IN ('PENDING_INVENTORY','PENDING_FRAUD_REVIEW')`, orderID)
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE orders SET status='PENDING_PAYMENT',updated_at=now()
		WHERE id=$1 AND status IN ('PENDING_INVENTORY','PENDING_FRAUD_REVIEW')`, orderID)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}

	var customerID, currency, checkoutID string
	var totalMinor int64
	var contact contracts.ContactData
	var delivery contracts.DeliveryAddressData
	if err := tx.QueryRow(ctx, `SELECT customer_id,total_minor,currency,COALESCE(checkout_id,''),
		COALESCE(contact_name,''),COALESCE(contact_email,''),COALESCE(contact_phone,''),
		COALESCE(delivery_address,''),COALESCE(delivery_city,''),COALESCE(delivery_postal_code,''),
		COALESCE(delivery_note,'') FROM orders WHERE id=$1`, orderID).Scan(
		&customerID, &totalMinor, &currency, &checkoutID,
		&contact.Name, &contact.Email, &contact.Phone,
		&delivery.Address, &delivery.City, &delivery.PostalCode, &delivery.Note); err != nil {
		return err
	}
	lineRows, err := tx.Query(ctx, `SELECT product_id,quantity,unit_price_minor,COALESCE(merchant_id,''),
		COALESCE(merchant_name,''),COALESCE(merchant_type,'')
		FROM order_lines WHERE order_id=$1 ORDER BY product_id`, orderID)
	if err != nil {
		return err
	}
	lines := make([]contracts.OrderLineData, 0)
	for lineRows.Next() {
		var line contracts.OrderLineData
		if err := lineRows.Scan(&line.ProductID, &line.Quantity, &line.UnitPriceMinor,
			&line.MerchantID, &line.MerchantName, &line.MerchantType); err != nil {
			lineRows.Close()
			return err
		}
		lines = append(lines, line)
	}
	if err := lineRows.Err(); err != nil {
		lineRows.Close()
		return err
	}
	lineRows.Close()
	event := contracts.NewEvent(ctx, contracts.PaymentRequested, "orders", "order", orderID,
		correlationID, causationID, contracts.PaymentRequestedData{
			OrderID: orderID, CheckoutID: checkoutID, CustomerID: customerID,
			PaymentMethod: paymentMethod, TotalMinor: totalMinor, Currency: currency,
			Lines: lines, Contact: contact, Delivery: delivery,
		}, time.Now().UTC())
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO outbox(id,topic,event_key,payload,occurred_at)
		VALUES($1,'commerce.payments.v1',$2,$3,$4)`, event.ID, orderID, payload, event.OccurredAt)
	return err
}

func consumeFraudAssessments(ctx context.Context, a *app, brokers []string) {
	err := eventbus.ConsumeBatched(ctx, brokers, "commerce.fraud.v1", "orders-fraud-assessment-v1", a.db,
		func(ctx context.Context, raw []byte) error {
			var event contracts.Event[contracts.FraudAssessmentData]
			if err := json.Unmarshal(raw, &event); err != nil {
				return err
			}
			if event.Type != contracts.FraudAssessmentCompleted {
				return nil
			}
			return a.applyFraudAssessment(ctx, event)
		})
	if err != nil {
		log.Printf("fraud assessment consumer stopped: %v", err)
	}
}

func (a *app) applyFraudAssessment(ctx context.Context, event contracts.Event[contracts.FraudAssessmentData]) error {
	assessment := event.Data
	if event.ID == "" || assessment.OrderID == "" {
		return eventbus.Permanent(errors.New("fraud assessment is missing its event or order ID"))
	}
	if assessment.Decision != "ALLOW" && assessment.Decision != "REVIEW" && assessment.Decision != "DENY" {
		return eventbus.Permanent(errors.New("fraud assessment contains an unsupported decision"))
	}
	tx, err := eventbus.Begin(ctx, a.db)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `INSERT INTO processed_events(event_id) VALUES($1) ON CONFLICT DO NOTHING`, event.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return tx.Commit(ctx)
	}
	var status, currentDecision, customerID string
	var inventoryReserved bool
	if err := tx.QueryRow(ctx, `SELECT status,fraud_decision,inventory_reserved,customer_id
		FROM orders WHERE id=$1 FOR UPDATE`, assessment.OrderID).Scan(
		&status, &currentDecision, &inventoryReserved, &customerID); err != nil {
		return err
	}
	if currentDecision == "ALLOW" || currentDecision == "DENY" ||
		(currentDecision == "REVIEW" && assessment.Decision == "REVIEW") {
		return tx.Commit(ctx)
	}
	if currentDecision != "PENDING" && currentDecision != "REVIEW" {
		return eventbus.Permanent(fmt.Errorf("order has unsupported fraud state %q", currentDecision))
	}

	switch assessment.Decision {
	case "REVIEW":
		if _, err := tx.Exec(ctx, `UPDATE orders SET fraud_decision='REVIEW',
			status=CASE WHEN status IN ('PENDING_INVENTORY','PENDING_PAYMENT') THEN 'PENDING_FRAUD_REVIEW' ELSE status END,
			updated_at=now() WHERE id=$1`, assessment.OrderID); err != nil {
			return err
		}
	case "DENY":
		if isTerminalOrderStatus(status) {
			_, err := tx.Exec(ctx, `UPDATE orders SET fraud_decision='DENY',updated_at=now() WHERE id=$1`,
				assessment.OrderID)
			if err != nil {
				return err
			}
			return tx.Commit(ctx)
		}
		if _, err := tx.Exec(ctx, `UPDATE orders SET fraud_decision='DENY',status='FAILED',updated_at=now()
			WHERE id=$1`, assessment.OrderID); err != nil {
			return err
		}
		failed := contracts.NewEvent(ctx, contracts.OrderFailed, "orders", "order", assessment.OrderID,
			event.CorrelationID, event.ID, contracts.OrderFailedData{
				OrderID: assessment.OrderID, CustomerID: customerID, Reason: "fraud_review_declined",
			}, time.Now().UTC())
		if err := queueOrderEvent(ctx, tx, failed); err != nil {
			return err
		}
	case "ALLOW":
		if _, err := tx.Exec(ctx, `UPDATE orders SET fraud_decision='ALLOW',updated_at=now() WHERE id=$1`,
			assessment.OrderID); err != nil {
			return err
		}
		if isTerminalOrderStatus(status) {
			return tx.Commit(ctx)
		}
		if inventoryReserved {
			if err := activateOrderPayment(ctx, tx, assessment.OrderID, event.CorrelationID, event.ID); err != nil {
				return err
			}
		} else if status == "PENDING_FRAUD_REVIEW" {
			if _, err := tx.Exec(ctx, `UPDATE orders SET status='PENDING_INVENTORY',updated_at=now() WHERE id=$1`,
				assessment.OrderID); err != nil {
				return err
			}
		}
	}
	return tx.Commit(ctx)
}

func isTerminalOrderStatus(status string) bool {
	switch status {
	case "PAID", "FAILED", "CANCELLED", "REFUND_REQUESTED", "REFUNDED":
		return true
	default:
		return false
	}
}

func markOrderPaid(ctx context.Context, tx pgx.Tx, orderID, customerID, paymentID, providerReference, correlationID, causationID string) error {
	tag, err := tx.Exec(ctx, `UPDATE orders SET status='PAID',updated_at=now()
		WHERE id=$1 AND status IN ('PENDING_PAYMENT','CONFIRMED')`, orderID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	event := contracts.NewEvent(ctx, contracts.OrderPaid, "orders", "order", orderID, correlationID, causationID,
		contracts.OrderPaidData{OrderID: orderID, CustomerID: customerID, PaymentID: paymentID,
			ProviderReference: providerReference}, time.Now().UTC())
	return queueOrderEvent(ctx, tx, event)
}

// confirmOrder moves a cash-on-delivery order whose payment is authorized and
// whose stock is confirmed to CONFIRMED, which fulfilment treats as shippable.
func confirmOrder(ctx context.Context, tx pgx.Tx, orderID, correlationID, causationID string) error {
	var customerID, paymentMethod string
	err := tx.QueryRow(ctx, `UPDATE orders SET status='CONFIRMED',updated_at=now()
		WHERE id=$1 AND status='PENDING_PAYMENT' RETURNING customer_id,payment_method`, orderID).Scan(&customerID, &paymentMethod)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	event := contracts.NewEvent(ctx, contracts.OrderConfirmed, "orders", "order", orderID, correlationID, causationID,
		contracts.OrderConfirmedData{OrderID: orderID, CustomerID: customerID, PaymentMethod: paymentMethod}, time.Now().UTC())
	return queueOrderEvent(ctx, tx, event)
}

func queueOrderEvent[T any](ctx context.Context, tx pgx.Tx, event contracts.Event[T]) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO outbox(id,topic,event_key,payload,occurred_at)
		VALUES($1,'commerce.orders.v1',$2,$3,$4)`, event.ID, event.Key, payload, event.OccurredAt)
	return err
}
func consumePayments(ctx context.Context, a *app, brokers []string) {
	err := eventbus.ConsumeBatched(ctx, brokers, "commerce.payments.v1", "orders-payment-v1", a.db, func(ctx context.Context, raw []byte) error {
		var envelope contracts.Event[json.RawMessage]
		if err := json.Unmarshal(raw, &envelope); err != nil {
			return err
		}
		if envelope.Type == contracts.PaymentAuthorized {
			var authorized contracts.Event[contracts.PaymentAuthorizedData]
			if err := json.Unmarshal(raw, &authorized); err != nil {
				return err
			}
			return a.applyPaymentAuthorized(ctx, authorized)
		}
		if envelope.Type != contracts.PaymentCaptured && envelope.Type != contracts.PaymentRefunded {
			return nil
		}
		var captured contracts.Event[contracts.PaymentCapturedData]
		var refunded contracts.Event[contracts.PaymentRefundedData]
		if envelope.Type == contracts.PaymentCaptured {
			if err := json.Unmarshal(raw, &captured); err != nil {
				return err
			}
			if captured.Data.OrderID == "" || captured.Data.PaymentID == "" || captured.Data.ProviderReference == "" {
				return eventbus.Permanent(errors.New("captured payment is missing its order or provider reference"))
			}
		} else if err := json.Unmarshal(raw, &refunded); err != nil {
			return err
		}
		tx, err := eventbus.Begin(ctx, a.db)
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
		if envelope.Type == contracts.PaymentRefunded {
			// A partial refund leaves the order in its current state; only a
			// refund of everything captured makes it REFUNDED.
			if refunded.Data.RemainingMinor > 0 {
				return tx.Commit(ctx)
			}
			if _, err := tx.Exec(ctx, `UPDATE orders SET status='REFUNDED',updated_at=now()
				WHERE id=$1 AND status IN ('PAID','REFUND_REQUESTED','REFUNDED')`, refunded.Data.OrderID); err != nil {
				return err
			}
			return tx.Commit(ctx)
		}
		var status, customerID, paymentID, providerReference, orderCurrency string
		var reservationConfirmed bool
		var orderTotal int64
		if err := tx.QueryRow(ctx, `SELECT status,customer_id,reservation_confirmed,
			COALESCE(captured_payment_id,''),COALESCE(captured_provider_reference,''),total_minor,currency
			FROM orders WHERE id=$1 FOR UPDATE`, captured.Data.OrderID).Scan(
			&status, &customerID, &reservationConfirmed, &paymentID, &providerReference, &orderTotal, &orderCurrency); err != nil {
			return err
		}
		if !captureMatchesOrder(captured.Data.AmountMinor, captured.Data.Currency, orderTotal, orderCurrency) &&
			(status == "PENDING_PAYMENT" || status == "CONFIRMED") {
			// The provider collected a different amount than the order total:
			// never fulfil it; send it to refund reconciliation instead.
			status = "AMOUNT_MISMATCH"
		}
		if status == "PAID" {
			if paymentID != captured.Data.PaymentID || providerReference != captured.Data.ProviderReference {
				return eventbus.Permanent(errors.New("order is already paid by a different payment"))
			}
			return tx.Commit(ctx)
		}
		if status == "REFUNDED" {
			return eventbus.Permanent(errors.New("captured payment arrived for a refunded order"))
		}
		if status == "PENDING_PAYMENT" || status == "CONFIRMED" {
			if paymentID != "" && (paymentID != captured.Data.PaymentID || providerReference != captured.Data.ProviderReference) {
				return eventbus.Permanent(errors.New("order has a conflicting captured payment"))
			}
			if _, err := tx.Exec(ctx, `UPDATE orders SET captured_payment_id=$2,captured_provider_reference=$3,updated_at=now()
				WHERE id=$1`, captured.Data.OrderID, captured.Data.PaymentID, captured.Data.ProviderReference); err != nil {
				return err
			}
			if reservationConfirmed {
				if err := markOrderPaid(ctx, tx, captured.Data.OrderID, customerID, captured.Data.PaymentID,
					captured.Data.ProviderReference, captured.CorrelationID, captured.ID); err != nil {
					return err
				}
			}
			return tx.Commit(ctx)
		}

		if _, err := tx.Exec(ctx, `UPDATE orders SET status='REFUND_REQUESTED',captured_payment_id=$2,
			captured_provider_reference=$3,updated_at=now() WHERE id=$1`,
			captured.Data.OrderID, captured.Data.PaymentID, captured.Data.ProviderReference); err != nil {
			return err
		}
		compensation := contracts.NewEvent(ctx, contracts.OrderPaymentCompensationRequired, "orders", "order",
			captured.Data.OrderID, captured.CorrelationID, captured.ID,
			contracts.OrderPaymentCompensationRequiredData{
				OrderID: captured.Data.OrderID, PaymentID: captured.Data.PaymentID,
				ProviderReference: captured.Data.ProviderReference, Reason: compensationReason(status),
			}, time.Now().UTC())
		if err := queueOrderEvent(ctx, tx, compensation); err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		log.Printf("payment consumer stopped: %v", err)
	}
}

// applyPaymentAuthorized records a cash-on-delivery authorization and confirms
// the order once inventory has confirmed its allocation.
func (a *app) applyPaymentAuthorized(ctx context.Context, event contracts.Event[contracts.PaymentAuthorizedData]) error {
	if event.Data.OrderID == "" || event.Data.PaymentID == "" {
		return eventbus.Permanent(errors.New("payment authorization is missing its order or payment ID"))
	}
	tx, err := eventbus.Begin(ctx, a.db)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, "INSERT INTO processed_events(event_id) VALUES($1) ON CONFLICT DO NOTHING", event.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return tx.Commit(ctx)
	}
	var status string
	var reservationConfirmed bool
	err = tx.QueryRow(ctx, `SELECT status,reservation_confirmed FROM orders WHERE id=$1 FOR UPDATE`, event.Data.OrderID).
		Scan(&status, &reservationConfirmed)
	if errors.Is(err, pgx.ErrNoRows) {
		log.Printf("ignoring payment authorization for unknown order %q", event.Data.OrderID)
		return tx.Commit(ctx)
	}
	if err != nil {
		return err
	}
	if status != "PENDING_PAYMENT" {
		return tx.Commit(ctx)
	}
	if _, err := tx.Exec(ctx, `UPDATE orders SET payment_authorized=TRUE,authorized_payment_id=$2,updated_at=now() WHERE id=$1`,
		event.Data.OrderID, event.Data.PaymentID); err != nil {
		return err
	}
	if reservationConfirmed {
		if err := confirmOrder(ctx, tx, event.Data.OrderID, event.CorrelationID, event.ID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func breakdownJSON(breakdown *contracts.PriceBreakdownData) []byte {
	if breakdown == nil {
		return nil
	}
	raw, _ := json.Marshal(breakdown)
	return raw
}

func compensationReason(status string) string {
	if status == "AMOUNT_MISMATCH" {
		return "captured amount does not match the order total"
	}
	return "payment captured after order became non-payable"
}

// captureMatchesOrder reports whether a capture covers exactly the order total.
// Events without an amount (published before amounts were added) are accepted.
func captureMatchesOrder(capturedMinor int64, capturedCurrency string, orderTotal int64, orderCurrency string) bool {
	if capturedMinor == 0 && capturedCurrency == "" {
		return true
	}
	return capturedMinor == orderTotal && strings.EqualFold(capturedCurrency, orderCurrency)
}

func consumeCheckouts(ctx context.Context, a *app, brokers []string) {
	err := eventbus.ConsumeBatched(ctx, brokers, "commerce.checkout.v1", "orders-checkout-v1", a.db, func(ctx context.Context, raw []byte) error {
		var event contracts.Event[contracts.CheckoutStartedData]
		if err := json.Unmarshal(raw, &event); err != nil {
			return err
		}
		if event.Type != contracts.CheckoutStarted {
			return nil
		}
		tx, err := eventbus.Begin(ctx, a.db)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
		tag, err := tx.Exec(ctx, "INSERT INTO processed_events(event_id) VALUES($1) ON CONFLICT DO NOTHING", event.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return tx.Commit(ctx)
		}
		idempotencyKey := "checkout:" + event.Data.CheckoutID
		var existingID string
		if err = tx.QueryRow(ctx, "SELECT id FROM orders WHERE checkout_id=$1", event.Data.CheckoutID).Scan(&existingID); err == nil {
			return tx.Commit(ctx)
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		orderID := ids.New()
		paymentMethod := normalizedPaymentMethod(event.Data.PaymentMethod)
		if paymentMethod == "" {
			return eventbus.Permanent(errors.New("checkout contains an unsupported payment method"))
		}
		if _, err = tx.Exec(ctx,
			"INSERT INTO orders(id,customer_id,status,total_minor,currency,idempotency_key,contact_name,contact_email,contact_phone,delivery_address,delivery_city,delivery_postal_code,delivery_note,checkout_id,payment_method,fraud_decision,breakdown) VALUES($1,$2,'PENDING_INVENTORY',$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,'PENDING',$15)",
			orderID, event.Data.CustomerID, event.Data.TotalMinor, event.Data.Currency, idempotencyKey, event.Data.Contact.Name, event.Data.Contact.Email, event.Data.Contact.Phone, event.Data.Delivery.Address, event.Data.Delivery.City, event.Data.Delivery.PostalCode, event.Data.Delivery.Note, event.Data.CheckoutID, paymentMethod, breakdownJSON(event.Data.Breakdown)); err != nil {
			return err
		}
		unitPrice := event.Data.TotalMinor / int64(event.Data.Quantity)
		lines := event.Data.Lines
		if len(lines) == 0 {
			lines = []contracts.OrderLineData{{ProductID: event.Data.ProductID, Quantity: event.Data.Quantity, UnitPriceMinor: unitPrice}}
		}
		for i := range lines {
			line := &lines[i]
			if line.ProductID == "" || line.Quantity < 1 {
				return eventbus.Permanent(errors.New("checkout contains an invalid order line"))
			}
			if line.UnitPriceMinor == 0 {
				line.UnitPriceMinor = unitPrice
			}
			if line.MerchantID == "" {
				line.MerchantID = "shopclass"
				line.MerchantName = "Pantreg"
				line.MerchantType = "OWN"
			}
			if _, err = tx.Exec(ctx, "INSERT INTO order_lines(order_id,product_id,quantity,unit_price_minor,merchant_id,merchant_name,merchant_type,vat_rate_bps,vat_minor,discount_minor,product_name) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)", orderID, line.ProductID, line.Quantity, line.UnitPriceMinor, line.MerchantID, line.MerchantName, line.MerchantType, line.VATRateBps, line.VATMinor, line.DiscountMinor, line.Name); err != nil {
				return err
			}
		}
		orderEvent := contracts.NewEvent(ctx, contracts.OrderPlaced, "orders", "order", orderID, event.CorrelationID, event.ID, contracts.OrderPlacedData{OrderID: orderID, CheckoutID: event.Data.CheckoutID, QuoteID: event.Data.QuoteID, CustomerID: event.Data.CustomerID, ProductID: event.Data.ProductID, Quantity: event.Data.Quantity, TotalMinor: event.Data.TotalMinor, Currency: event.Data.Currency, Lines: lines, Contact: event.Data.Contact, Delivery: event.Data.Delivery, Breakdown: event.Data.Breakdown}, time.Now().UTC())
		payload, _ := json.Marshal(orderEvent)
		if _, err = tx.Exec(ctx, "INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)",
			orderEvent.ID, "commerce.orders.v1", orderID, payload, orderEvent.OccurredAt); err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		log.Printf("checkout consumer stopped: %v", err)
	}
}

func relay(c context.Context, d *pgxpool.Pool, b []string) {
	eventbus.RunOutboxRelay(c, d, b)
}
