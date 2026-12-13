package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/audit"
	"github.com/shopclass/commerce/platform/dbx"
	"github.com/shopclass/commerce/platform/eventbus"
	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/ids"
	"github.com/shopclass/commerce/platform/migrate"
	"github.com/shopclass/commerce/platform/principal"
	"github.com/shopclass/commerce/platform/staff"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

//go:embed migrations/*.sql
var migrations embed.FS

type payment struct {
	ID      string `json:"id"`
	OrderID string `json:"orderId"`
	Status  string `json:"status"`
}
type paymentReconciliationItem struct {
	OrderID       string    `json:"orderId"`
	Status        string    `json:"status"`
	AmountMinor   int64     `json:"amountMinor"`
	Currency      string    `json:"currency"`
	PaymentMethod string    `json:"paymentMethod"`
	ProviderOrder string    `json:"providerOrderId,omitempty"`
	ProviderState string    `json:"providerState"`
	UpdatedAt     time.Time `json:"updatedAt"`
}
type app struct {
	db        *pgxpool.Pool
	raiAccept *raiAcceptProvider
}

const refundTransactionTimeout = 3 * time.Second
const maintenanceInterval = time.Hour
const providerNotificationRetention = 30 * 24 * time.Hour
const publishedOutboxRetention = 7 * 24 * time.Hour

func boundedTransactionContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, refundTransactionTimeout)
}

func main() {
	httpx.RefuseDevelopmentSecrets()
	c, stop := httpx.NewSignalContext()
	defer stop()
	d := connect(c, env("DATABASE_URL"))
	defer d.Close()
	if err := migrate.Apply(c, d, migrations, "migrations"); err != nil {
		log.Fatal(err)
	}
	raiAccept, raiAcceptErr := raiAcceptFromEnv()
	if raiAcceptErr != nil {
		log.Printf("Raiffeisen payments are disabled: %v", raiAcceptErr)
	}
	a := &app{db: d, raiAccept: raiAccept}
	b := strings.Split(env("KAFKA_BOOTSTRAP_SERVERS"), ",")
	go consume(c, a, b)
	go consumeCancellations(c, a, b)
	go consumeDeliveries(c, a, b)
	go relay(c, d, b)
	go a.runMaintenance(c)
	m := http.NewServeMux()
	m.HandleFunc("GET /healthz", a.health)
	m.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) { httpx.JSON(w, 200, map[string]string{"status": "ok"}) })
	m.HandleFunc("GET /readyz", a.health)
	if os.Getenv("PAYMENTS_DEV_WEBHOOK") == "true" {
		// Signed test capture endpoint for local smoke tests only. It marks
		// any order paid with a shared secret and must never run in production.
		log.Print("PAYMENTS_DEV_WEBHOOK=true: development capture webhook is enabled")
		m.HandleFunc("POST /v1/provider-webhooks/captured", a.captured)
	}
	m.HandleFunc("POST /v1/provider-webhooks/raiaccept", a.raiAcceptWebhook)
	m.HandleFunc("GET /v1/payments/providers", a.paymentProviders)
	m.HandleFunc("POST /v1/payments/{orderID}/raiffeisen-session", a.raiffeisenSession)
	m.HandleFunc("GET /v1/admin/payments/reconciliation", a.paymentReconciliation)
	m.HandleFunc("POST /v1/admin/payments/{orderID}/refund", a.raiffeisenRefund)
	m.HandleFunc("POST /v1/admin/payments/{orderID}/manual-refund", a.manualRefund)
	if err := httpx.Serve(c, httpx.NewServer(":8084", httpx.Correlation(principal.Protect(httpx.WithServiceMetrics(m, os.Getenv("METRICS_TOKEN"), d,
		httpx.Gauge{Name: "payments_refund_required", Help: "Captured payments that owe the customer a refund.",
			Query: `SELECT '', count(*)::float8 FROM payments WHERE provider_state='REFUND_REQUIRED' AND status='CAPTURED'`},
		httpx.Gauge{Name: "payments_uncertain", Help: "Payments whose provider state needs reconciliation.",
			Query: `SELECT '', count(*)::float8 FROM payments WHERE provider_state='UNCERTAIN'`},
		httpx.Gauge{Name: "payments_duplicate_captures_open", Help: "Verified double charges not yet refunded.",
			Query: `SELECT '', count(*)::float8 FROM duplicate_captures WHERE resolved_at IS NULL`},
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

func (a *app) runMaintenance(ctx context.Context) {
	ticker := time.NewTicker(maintenanceInterval)
	defer ticker.Stop()
	if err := a.purgeRetention(ctx); err != nil {
		log.Printf("payment data retention pass failed: %v", err)
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := a.purgeRetention(ctx); err != nil {
				log.Printf("payment data retention pass failed: %v", err)
			}
		}
	}
}

func (a *app) purgeRetention(ctx context.Context) error {
	maintenanceCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := a.db.Begin(maintenanceCtx)
	if err != nil {
		return err
	}
	defer tx.Rollback(maintenanceCtx)
	if _, err := tx.Exec(maintenanceCtx, `DELETE FROM provider_notifications
		WHERE received_at < now()-($1::bigint * interval '1 second')`,
		int64(providerNotificationRetention/time.Second)); err != nil {
		return err
	}
	if _, err := tx.Exec(maintenanceCtx, `DELETE FROM outbox
		WHERE published_at IS NOT NULL AND published_at < now()-($1::bigint * interval '1 second')`,
		int64(publishedOutboxRetention/time.Second)); err != nil {
		return err
	}
	return tx.Commit(maintenanceCtx)
}
func consume(c context.Context, a *app, b []string) {
	if e := eventbus.Consume(c, b, "commerce.payments.v1", "payments-request-v1", func(c context.Context, raw []byte) error {
		var ev contracts.Event[contracts.PaymentRequestedData]
		if e := json.Unmarshal(raw, &ev); e != nil {
			return e
		}
		if ev.Type != contracts.PaymentRequested {
			return nil
		}
		tx, e := a.db.Begin(c)
		if e != nil {
			return e
		}
		defer tx.Rollback(c)
		tag, e := tx.Exec(c, "INSERT INTO processed_events(event_id) VALUES($1) ON CONFLICT DO NOTHING", ev.ID)
		if e != nil {
			return e
		}
		if tag.RowsAffected() == 0 {
			return tx.Commit(c)
		}
		if _, e = tx.Exec(c, "SELECT pg_advisory_xact_lock(hashtext($1))", ev.Data.OrderID); e != nil {
			return e
		}
		var closed bool
		if e = tx.QueryRow(c, `SELECT EXISTS(SELECT 1 FROM cancelled_orders WHERE order_id=$1)
			OR EXISTS(SELECT 1 FROM failed_orders WHERE order_id=$1)`, ev.Data.OrderID).Scan(&closed); e != nil {
			return e
		}
		if closed {
			return tx.Commit(c)
		}
		method := normalizedPaymentMethod(ev.Data.PaymentMethod)
		if method == "" {
			return eventbus.Permanent(errors.New("payment request contains an unsupported method"))
		}
		var providerPayload []byte
		if method == "RAIFFEISEN" {
			providerPayload, e = json.Marshal(ev.Data)
			if e != nil {
				return e
			}
		}
		paymentID := ids.New()
		status, providerState := "PENDING", "NOT_STARTED"
		if method == "COD" {
			// Cash on delivery is accepted now and collected by the courier.
			status, providerState = "AUTHORIZED", "COD_AWAITING_DELIVERY"
		}
		inserted, e := tx.Exec(c, `INSERT INTO payments(id,order_id,status,amount_minor,currency,customer_id,payment_method,provider_payload,provider_state)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT(order_id) DO NOTHING`,
			paymentID, ev.Data.OrderID, status, ev.Data.TotalMinor, ev.Data.Currency, ev.Data.CustomerID, method, providerPayload, providerState)
		if e != nil {
			return e
		}
		if method == "COD" && inserted.RowsAffected() == 1 {
			authorized := contracts.NewEvent(c, contracts.PaymentAuthorized, "payments", "order", ev.Data.OrderID,
				ev.CorrelationID, ev.ID, contracts.PaymentAuthorizedData{
					OrderID: ev.Data.OrderID, PaymentID: paymentID, PaymentMethod: method,
					AmountMinor: ev.Data.TotalMinor, Currency: ev.Data.Currency,
				}, time.Now().UTC())
			raw, e := json.Marshal(authorized)
			if e != nil {
				return e
			}
			if _, e = tx.Exec(c, "INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)",
				authorized.ID, "commerce.payments.v1", authorized.Key, raw, authorized.OccurredAt); e != nil {
				return e
			}
		}
		return tx.Commit(c)
	}); e != nil {
		log.Printf("payment consumer stopped: %v", e)
	}
}

func consumeCancellations(ctx context.Context, a *app, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.orders.v1", "payments-order-cancel-v1", func(ctx context.Context, raw []byte) error {
		var envelope contracts.Event[json.RawMessage]
		if err := json.Unmarshal(raw, &envelope); err != nil {
			return err
		}
		if envelope.Type != contracts.OrderCancelled && envelope.Type != contracts.OrderFailed &&
			envelope.Type != contracts.OrderPaymentCompensationRequired {
			return nil
		}
		var orderID, eventID, closeState string
		switch envelope.Type {
		case contracts.OrderCancelled:
			var event contracts.Event[contracts.OrderCancelledData]
			if err := json.Unmarshal(raw, &event); err != nil {
				return err
			}
			orderID, eventID, closeState = event.Data.OrderID, event.ID, "CANCELLED"
		case contracts.OrderFailed:
			var event contracts.Event[contracts.OrderFailedData]
			if err := json.Unmarshal(raw, &event); err != nil {
				return err
			}
			orderID, eventID, closeState = event.Data.OrderID, event.ID, "ORDER_FAILED"
		case contracts.OrderPaymentCompensationRequired:
			var event contracts.Event[contracts.OrderPaymentCompensationRequiredData]
			if err := json.Unmarshal(raw, &event); err != nil {
				return err
			}
			orderID, eventID, closeState = event.Data.OrderID, event.ID, "REFUND_REQUIRED"
		}
		if orderID == "" {
			return eventbus.Permanent(errors.New("order outcome event is missing its order ID"))
		}
		tx, err := a.db.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
		tag, err := tx.Exec(ctx, "INSERT INTO processed_events(event_id) VALUES($1) ON CONFLICT DO NOTHING", eventID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return tx.Commit(ctx)
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", orderID); err != nil {
			return err
		}
		if closeState == "CANCELLED" {
			if _, err := tx.Exec(ctx, `INSERT INTO cancelled_orders(order_id,event_id)
				VALUES($1,$2) ON CONFLICT(order_id) DO NOTHING`, orderID, eventID); err != nil {
				return err
			}
		} else if closeState == "ORDER_FAILED" {
			if _, err := tx.Exec(ctx, `INSERT INTO failed_orders(order_id,event_id)
				VALUES($1,$2) ON CONFLICT(order_id) DO NOTHING`, orderID, eventID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE payments SET
			order_closed=TRUE,
			status=CASE WHEN status IN ('PENDING','AUTHORIZED') THEN 'FAILED' ELSE status END,
			provider_state=CASE
				WHEN status='CAPTURED' OR $2='REFUND_REQUIRED' THEN 'REFUND_REQUIRED'
				WHEN provider_state IN ('UNCERTAIN','CREATING_ORDER','CREATING_SESSION','ORDER_CREATED','SESSION_READY') THEN provider_state
				ELSE $2
			END,
			updated_at=now()
			WHERE order_id=$1 AND status IN ('PENDING','AUTHORIZED','CAPTURED')`, orderID, closeState); err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		log.Printf("payment cancellation consumer stopped: %v", err)
	}
}

// consumeDeliveries captures cash-on-delivery payments when the shipment is
// delivered: the courier collected the cash at the door. Courier remittance is
// reconciled separately against these captures.
func consumeDeliveries(ctx context.Context, a *app, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.fulfilment.v1", "payments-cod-delivery-v1", func(ctx context.Context, raw []byte) error {
		var envelope contracts.Event[json.RawMessage]
		if err := json.Unmarshal(raw, &envelope); err != nil {
			return err
		}
		switch envelope.Type {
		case contracts.OrderDelivered:
			var event contracts.Event[contracts.OrderDeliveredData]
			if err := json.Unmarshal(raw, &event); err != nil {
				return err
			}
			return a.captureCashOnDelivery(ctx, event)
		case contracts.ReturnReceived:
			var event contracts.Event[contracts.ReturnReceivedData]
			if err := json.Unmarshal(raw, &event); err != nil {
				return err
			}
			return a.queueReturnRefund(ctx, event)
		default:
			return nil
		}
	})
	if err != nil {
		log.Printf("payment delivery consumer stopped: %v", err)
	}
}

// queueReturnRefund flags a payment whose goods came back for refund. The
// refund itself is executed by an administrator (card: RaiAccept refund API;
// cash on delivery: manual-refund endpoint after paying the customer).
func (a *app) queueReturnRefund(ctx context.Context, event contracts.Event[contracts.ReturnReceivedData]) error {
	tx, err := a.db.Begin(ctx)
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
	if _, err := tx.Exec(ctx, `UPDATE payments SET provider_state='REFUND_REQUIRED',
		refund_due_reason=$2,updated_at=now()
		WHERE order_id=$1 AND status='CAPTURED'`, event.Data.OrderID, "return "+event.Data.ReturnID+" received"); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *app) captureCashOnDelivery(ctx context.Context, event contracts.Event[contracts.OrderDeliveredData]) error {
	tx, err := a.db.Begin(ctx)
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
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", event.Data.OrderID); err != nil {
		return err
	}
	var paymentID, status, method string
	var amountMinor int64
	var currency string
	err = tx.QueryRow(ctx, `SELECT id,status,payment_method,amount_minor,currency FROM payments WHERE order_id=$1 FOR UPDATE`,
		event.Data.OrderID).Scan(&paymentID, &status, &method, &amountMinor, &currency)
	if errors.Is(err, pgx.ErrNoRows) {
		return tx.Commit(ctx)
	}
	if err != nil {
		return err
	}
	if method != "COD" || status != "AUTHORIZED" {
		return tx.Commit(ctx)
	}
	reference := "COD-" + event.Data.OrderID
	if _, err := tx.Exec(ctx, `UPDATE payments SET status='CAPTURED',provider_reference=$2,provider_state='CAPTURED',updated_at=now()
		WHERE id=$1`, paymentID, reference); err != nil {
		return err
	}
	captured := contracts.NewEvent(ctx, contracts.PaymentCaptured, "payments", "order", event.Data.OrderID,
		event.CorrelationID, event.ID, contracts.PaymentCapturedData{
			OrderID: event.Data.OrderID, PaymentID: paymentID, ProviderReference: reference,
			AmountMinor: amountMinor, Currency: currency,
		}, time.Now().UTC())
	payload, err := json.Marshal(captured)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)",
		captured.ID, "commerce.payments.v1", captured.Key, payload, captured.OccurredAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *app) captured(w http.ResponseWriter, r *http.Request) {
	var body struct {
		OrderID           string `json:"orderId"`
		ProviderReference string `json:"providerReference"`
	}
	if e := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); e != nil || body.OrderID == "" || body.ProviderReference == "" {
		httpx.Error(w, 400, "invalid provider webhook")
		return
	}
	secret := os.Getenv("PAYMENT_WEBHOOK_SECRET")
	if secret == "" {
		httpx.Error(w, 503, "webhook verification unavailable")
		return
	}
	if !verifySignature(secret, body.OrderID, body.ProviderReference, r.Header.Get("X-Provider-Signature")) {
		httpx.Error(w, 401, "invalid webhook signature")
		return
	}
	newNotification, err := a.recordProviderNotification(r.Context(), "capture",
		providerNotificationKey("capture", body.OrderID, body.ProviderReference))
	if err != nil {
		httpx.Error(w, 503, "could not acknowledge provider webhook")
		return
	}
	if !newNotification {
		httpx.JSON(w, 200, map[string]string{"status": "accepted"})
		return
	}
	a.capturePayment(w, r, body.OrderID, body.ProviderReference, false)
}

func (a *app) recordProviderNotification(ctx context.Context, provider, notificationKey string) (bool, error) {
	if provider == "" || notificationKey == "" || len(notificationKey) > 512 {
		return false, errors.New("invalid provider notification key")
	}
	tag, err := a.db.Exec(ctx, `INSERT INTO provider_notifications(provider,notification_key)
		VALUES($1,$2) ON CONFLICT(notification_key) DO NOTHING`, provider, notificationKey)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func providerNotificationKey(parts ...string) string {
	return strings.Join(parts, ":")
}

// capturePayment records a capture. verified is true when the provider has
// confirmed the transaction server-side (RaiAccept): a second, different
// verified capture for an already-paid order is a real double charge, so it
// is recorded for refund instead of being rejected.
func (a *app) capturePayment(w http.ResponseWriter, r *http.Request, orderID, providerReference string, verified bool) {
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	var paymentID, status, providerState, storedReference, currency string
	var orderClosed bool
	var amountMinor int64
	err = tx.QueryRow(r.Context(), `SELECT id,status,provider_state,order_closed,COALESCE(provider_reference,''),amount_minor,currency
		FROM payments WHERE order_id=$1 FOR UPDATE`, orderID).Scan(
		&paymentID, &status, &providerState, &orderClosed, &storedReference, &amountMinor, &currency)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, 404, "payment not found")
		return
	}
	if err != nil {
		httpx.Error(w, 503, "could not read payment")
		return
	}
	applyCapture, duplicate, compensationRequired := captureDecision(status, providerState, orderClosed, storedReference, providerReference)
	if duplicate {
		if err := tx.Commit(r.Context()); err != nil {
			httpx.Error(w, 500, "could not acknowledge payment retry")
			return
		}
		httpx.JSON(w, 200, map[string]string{"status": "accepted"})
		return
	}
	if !applyCapture {
		if verified && status == "CAPTURED" && storedReference != "" && storedReference != providerReference {
			if _, err := tx.Exec(r.Context(), `INSERT INTO duplicate_captures(order_id,payment_id,provider_reference,amount_minor,currency)
				VALUES($1,$2,$3,$4,$5) ON CONFLICT(provider_reference) DO NOTHING`,
				orderID, paymentID, providerReference, amountMinor, currency); err != nil {
				httpx.Error(w, 500, "could not record duplicate capture")
				return
			}
			if err := tx.Commit(r.Context()); err != nil {
				httpx.Error(w, 500, "could not record duplicate capture")
				return
			}
			log.Printf("duplicate verified capture for order %s recorded for refund", orderID)
			httpx.JSON(w, 200, map[string]string{"status": "duplicate_recorded"})
			return
		}
		httpx.Error(w, 409, "payment is not pending or capture reference conflicts")
		return
	}
	nextProviderState := "CAPTURED"
	if compensationRequired {
		nextProviderState = "REFUND_REQUIRED"
	}
	if _, err = tx.Exec(r.Context(), `UPDATE payments SET status='CAPTURED',provider_reference=$2,
		provider_state=$3,updated_at=now() WHERE id=$1`, paymentID, providerReference, nextProviderState); err != nil {
		httpx.Error(w, 500, "could not update payment")
		return
	}
	ev := contracts.NewEvent(r.Context(), contracts.PaymentCaptured, "payments", "order", orderID, httpx.CorrelationID(r), "", contracts.PaymentCapturedData{OrderID: orderID, PaymentID: paymentID, ProviderReference: providerReference,
		AmountMinor: amountMinor, Currency: currency}, time.Now().UTC())
	raw, _ := json.Marshal(ev)
	if _, err = tx.Exec(r.Context(), "INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)", ev.ID, "commerce.payments.v1", ev.Key, raw, ev.OccurredAt); err != nil {
		httpx.Error(w, 500, "could not queue payment event")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "could not commit payment")
		return
	}
	httpx.JSON(w, 200, map[string]string{"status": "accepted"})
}

func (a *app) paymentProviders(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, map[string]bool{"raiffeisen": a.raiAccept.ready()})
}

func (a *app) raiffeisenRefund(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.RefundsManage) {
		return
	}
	var body struct {
		AmountMinor int64  `json:"amountMinor"`
		Reason      string `json:"reason"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil ||
		body.AmountMinor <= 0 || strings.TrimSpace(body.Reason) == "" {
		httpx.Error(w, http.StatusBadRequest, "a positive amount and reason are required")
		return
	}
	idempotencyKey := r.Header.Get("Idempotency-Key")
	if idempotencyKey == "" {
		httpx.Error(w, http.StatusBadRequest, "Idempotency-Key is required")
		return
	}
	if !a.raiAccept.ready() {
		httpx.Error(w, http.StatusServiceUnavailable, "Raiffeisen refunds are not configured")
		return
	}
	orderID := r.PathValue("orderID")
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "payment service unavailable")
		return
	}
	defer tx.Rollback(r.Context())

	var existingID string
	if err := tx.QueryRow(r.Context(), "SELECT id FROM refunds WHERE idempotency_key=$1", idempotencyKey).Scan(&existingID); err == nil {
		if err := tx.Commit(r.Context()); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not acknowledge refund")
			return
		}
		httpx.JSON(w, http.StatusAccepted, map[string]string{"refundId": existingID, "status": "PROCESSING"})
		return
	} else if !errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read refund")
		return
	}

	var paymentID, status, method, currency, providerOrderID, purchaseTransactionID string
	var amountMinor, refundedMinor int64
	err = tx.QueryRow(r.Context(), `SELECT id,status,payment_method,currency,COALESCE(provider_order_id,''),
		COALESCE(provider_reference,''),amount_minor,refund_amount_minor
		FROM payments WHERE order_id=$1 FOR UPDATE`, orderID).Scan(
		&paymentID, &status, &method, &currency, &providerOrderID,
		&purchaseTransactionID, &amountMinor, &refundedMinor)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "payment not found")
		return
	}
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read payment")
		return
	}
	remaining := amountMinor - refundedMinor
	if status != "CAPTURED" || method != "RAIFFEISEN" ||
		providerOrderID == "" || purchaseTransactionID == "" {
		httpx.Error(w, http.StatusConflict, "payment is not eligible for RaiAccept refund")
		return
	}
	if body.AmountMinor > remaining {
		httpx.Error(w, http.StatusConflict, "refund amount exceeds the remaining captured amount")
		return
	}

	refundID := ids.New()
	if _, err := tx.Exec(r.Context(), `INSERT INTO refunds
		(id,idempotency_key,order_id,payment_id,amount_minor,currency,reason,status)
		VALUES($1,$2,$3,$4,$5,$6,$7,'PROCESSING')`,
		refundID, idempotencyKey, orderID, paymentID, body.AmountMinor, currency, strings.TrimSpace(body.Reason)); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not record refund")
		return
	}
	if _, err := tx.Exec(r.Context(), "UPDATE payments SET provider_state='REFUNDING',updated_at=now() WHERE id=$1", paymentID); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not mark refund in progress")
		return
	}
	// Logged when staff start the refund: the bank's reference does not exist
	// yet, and a refund the bank leaves uncertain must still be on record.
	if err := audit.Record(r.Context(), tx, r, "payments", "refund.card", "order", orderID,
		auditAmount(body.AmountMinor, currency)+" · "+strings.TrimSpace(body.Reason)); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not record the activity log")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not start refund")
		return
	}

	token, err := a.raiAccept.accessToken(r.Context())
	if err != nil {
		a.updateRefundState(r.Context(), orderID, refundID, "UNCERTAIN", "")
		httpx.Error(w, http.StatusBadGateway, "could not authenticate with Raiffeisen")
		return
	}
	refundReference, err := a.raiAccept.refund(r.Context(), token, providerOrderID, purchaseTransactionID, body.AmountMinor, currency)
	if err != nil {
		a.updateRefundState(r.Context(), orderID, refundID, raiAcceptRefundFailureState(err), "")
		httpx.Error(w, http.StatusBadGateway, "could not submit RaiAccept refund")
		return
	}
	details, err := a.raiAccept.verifyTransaction(r.Context(), providerOrderID, refundReference)
	if err != nil {
		a.updateRefundState(r.Context(), orderID, refundID, "UNCERTAIN", refundReference)
		httpx.Error(w, http.StatusBadGateway, "refund was submitted but could not be verified")
		return
	}
	transaction := details.Transaction
	if details.Order.Invoice.MerchantOrderReference != orderID ||
		details.Transaction.TransactionID != refundReference ||
		strings.ToUpper(transaction.TransactionType) != "REFUND" ||
		!strings.EqualFold(transaction.TransactionCurrency, currency) ||
		!raiAcceptAmountMatches(transaction.TransactionAmount, body.AmountMinor) {
		a.updateRefundState(r.Context(), orderID, refundID, "UNCERTAIN", refundReference)
		httpx.Error(w, http.StatusConflict, "RaiAccept refund verification does not match")
		return
	}
	switch strings.ToUpper(transaction.Status) {
	case "SUCCESS", "PAID":
		a.completeRefund(r.Context(), orderID, paymentID, refundID, refundReference, body.AmountMinor, amountMinor, currency)
		httpx.JSON(w, http.StatusOK, map[string]any{"refundId": refundID, "status": "SUCCEEDED", "refundReference": refundReference})
	case "FAILED", "CANCELED", "ABANDONED":
		a.updateRefundState(r.Context(), orderID, refundID, "FAILED", refundReference)
		httpx.Error(w, http.StatusConflict, "RaiAccept refund was rejected")
	default:
		a.updateRefundState(r.Context(), orderID, refundID, "PROCESSING", refundReference)
		httpx.JSON(w, http.StatusAccepted, map[string]any{"refundId": refundID, "status": "PROCESSING", "refundReference": refundReference})
	}
}

func raiAcceptRefundFailureState(err error) string {
	var apiErr *raiAcceptAPIError
	if errors.As(err, &apiErr) && !apiErr.ambiguous {
		return "FAILED"
	}
	return "UNCERTAIN"
}

func (a *app) updateRefundState(requestCtx context.Context, orderID, refundID, state, providerReference string) {
	ctx, cancel := boundedTransactionContext(requestCtx)
	defer cancel()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		log.Printf("could not begin refund state update for order %s", orderID)
		return
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `UPDATE refunds SET status=$2,provider_reference=NULLIF($3,''),
		completed_at=CASE WHEN $2 IN ('SUCCEEDED','FAILED') THEN now() ELSE completed_at END
		WHERE id=$1`, refundID, state, providerReference); err != nil {
		log.Printf("could not update refund state for order %s", orderID)
		return
	}
	if state == "FAILED" {
		if _, err := tx.Exec(ctx, `UPDATE payments SET provider_state='NOT_STARTED',updated_at=now()
			WHERE order_id=$1 AND status='CAPTURED' AND provider_state='REFUNDING'`, orderID); err != nil {
			log.Printf("could not reset payment provider state for order %s", orderID)
			return
		}
	}
	_ = tx.Commit(ctx)
}

func (a *app) completeRefund(requestCtx context.Context, orderID, paymentID, refundID, refundReference string, amountMinor, capturedMinor int64, currency string) {
	ctx, cancel := boundedTransactionContext(requestCtx)
	defer cancel()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		log.Printf("could not begin refund completion for order %s", orderID)
		return
	}
	defer tx.Rollback(ctx)
	var refundedMinor int64
	if err := tx.QueryRow(ctx, "SELECT refund_amount_minor FROM payments WHERE id=$1 FOR UPDATE", paymentID).Scan(&refundedMinor); err != nil {
		log.Printf("could not read refund amount for payment %s", paymentID)
		return
	}
	newRefundedMinor := refundedMinor + amountMinor
	nextStatus := "CAPTURED"
	if newRefundedMinor >= capturedMinor {
		nextStatus = "REFUNDED"
	}
	if _, err := tx.Exec(ctx, `UPDATE refunds SET status='SUCCEEDED',provider_reference=$2,completed_at=now() WHERE id=$1`,
		refundID, refundReference); err != nil {
		return
	}
	if _, err := tx.Exec(ctx, `UPDATE payments SET status=$2,refund_amount_minor=$3,refund_reference=$4,
		provider_state='REFUND_SUCCEEDED',updated_at=now() WHERE id=$1`,
		paymentID, nextStatus, newRefundedMinor, refundReference); err != nil {
		return
	}
	event := contracts.NewEvent(ctx, contracts.PaymentRefunded, "payments", "payment", paymentID, refundID, refundID, contracts.PaymentRefundedData{
		OrderID: orderID, PaymentID: paymentID, AmountMinor: amountMinor, Currency: currency,
		RefundReference: refundReference, RemainingMinor: capturedMinor - newRefundedMinor,
	}, time.Now().UTC())
	raw, _ := json.Marshal(event)
	if _, err := tx.Exec(ctx, "INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)",
		event.ID, "commerce.payments.v1", event.Key, raw, event.OccurredAt); err != nil {
		return
	}
	_ = tx.Commit(ctx)
}

// manualRefund records a refund paid outside the card provider (cash on
// delivery orders, bank transfer). It updates the payment, emits
// PaymentRefunded (order status, seller reversal, credit note) and is
// idempotent per Idempotency-Key.
func (a *app) manualRefund(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.RefundsManage) {
		return
	}
	var body struct {
		AmountMinor int64  `json:"amountMinor"`
		Reason      string `json:"reason"`
		Reference   string `json:"reference"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil || body.AmountMinor <= 0 ||
		strings.TrimSpace(body.Reason) == "" || strings.TrimSpace(body.Reference) == "" || len(body.Reference) > 120 {
		httpx.Error(w, http.StatusBadRequest, "a positive amount, reason and payout reference are required")
		return
	}
	idempotencyKey := r.Header.Get("Idempotency-Key")
	if idempotencyKey == "" {
		httpx.Error(w, http.StatusBadRequest, "Idempotency-Key is required")
		return
	}
	orderID := r.PathValue("orderID")
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "payment service unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	var existingID string
	if err := tx.QueryRow(r.Context(), "SELECT id FROM refunds WHERE idempotency_key=$1", idempotencyKey).Scan(&existingID); err == nil {
		httpx.JSON(w, http.StatusOK, map[string]string{"refundId": existingID, "status": "SUCCEEDED"})
		return
	}
	var paymentID, status, currency string
	var amountMinor, refundedMinor int64
	err = tx.QueryRow(r.Context(), `SELECT id,status,currency,amount_minor,refund_amount_minor
		FROM payments WHERE order_id=$1 FOR UPDATE`, orderID).Scan(&paymentID, &status, &currency, &amountMinor, &refundedMinor)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "payment not found")
		return
	}
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read payment")
		return
	}
	if status != "CAPTURED" {
		httpx.Error(w, http.StatusConflict, "only captured payments can be refunded")
		return
	}
	if body.AmountMinor > amountMinor-refundedMinor {
		httpx.Error(w, http.StatusConflict, "refund amount exceeds the remaining captured amount")
		return
	}
	refundID := ids.New()
	reference := "MANUAL-" + strings.TrimSpace(body.Reference)
	if _, err := tx.Exec(r.Context(), `INSERT INTO refunds(id,idempotency_key,order_id,payment_id,amount_minor,currency,reason,status,provider_reference)
		VALUES($1,$2,$3,$4,$5,$6,$7,'PROCESSING',$8)`, refundID, idempotencyKey, orderID, paymentID, body.AmountMinor,
		currency, strings.TrimSpace(body.Reason), reference); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not record refund")
		return
	}
	if err := audit.Record(r.Context(), tx, r, "payments", "refund.manual", "order", orderID,
		reference+" · "+auditAmount(body.AmountMinor, currency)); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not record the activity log")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not record refund")
		return
	}
	a.completeRefund(r.Context(), orderID, paymentID, refundID, reference, body.AmountMinor, amountMinor, currency)
	httpx.JSON(w, http.StatusOK, map[string]string{"refundId": refundID, "status": "SUCCEEDED", "refundReference": reference})
}

// auditAmount writes an amount for the activity log, e.g. "15.00 EUR".
func auditAmount(minor int64, currency string) string {
	return fmt.Sprintf("%d.%02d %s", minor/100, minor%100, currency)
}

func (a *app) paymentReconciliation(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.RefundsManage) {
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT order_id,status,amount_minor,currency,payment_method,
		COALESCE(provider_order_id,''),provider_state,updated_at
		FROM payments
		WHERE provider_state IN ('REFUND_REQUIRED','UNCERTAIN') OR
			order_id IN (SELECT order_id FROM duplicate_captures WHERE resolved_at IS NULL) OR
			(provider_state IN ('CREATING_ORDER','CREATING_SESSION','REFUNDING') AND updated_at < now()-interval '5 minutes') OR
			(order_closed=TRUE AND status='FAILED' AND provider_order_id IS NOT NULL)
		ORDER BY updated_at ASC LIMIT 100`)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read payment reconciliation queue")
		return
	}
	defer rows.Close()
	items := make([]paymentReconciliationItem, 0)
	for rows.Next() {
		var item paymentReconciliationItem
		if err := rows.Scan(&item.OrderID, &item.Status, &item.AmountMinor, &item.Currency,
			&item.PaymentMethod, &item.ProviderOrder, &item.ProviderState, &item.UpdatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not decode payment reconciliation queue")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read payment reconciliation queue")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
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

func (a *app) raiffeisenSession(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, http.StatusUnauthorized, "authenticated customer is required")
		return
	}
	if !a.raiAccept.ready() {
		httpx.Error(w, http.StatusServiceUnavailable, "Raiffeisen payments are not configured")
		return
	}
	orderID := r.PathValue("orderID")
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "payment service unavailable")
		return
	}
	defer tx.Rollback(r.Context())

	var status, method, storedCustomerID, providerOrderID, providerState string
	var payload []byte
	var redirectURL, sessionID string
	err = tx.QueryRow(r.Context(), `SELECT status,payment_method,COALESCE(customer_id,''),COALESCE(provider_order_id,''),
		provider_state,COALESCE(provider_redirect_url,''),COALESCE(provider_session_id,''),provider_payload
		FROM payments WHERE order_id=$1 FOR UPDATE`, orderID).Scan(
		&status, &method, &storedCustomerID, &providerOrderID, &providerState, &redirectURL, &sessionID, &payload)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && storedCustomerID != customerID) {
		httpx.Error(w, http.StatusNotFound, "payment not found")
		return
	}
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read payment")
		return
	}
	if method != "RAIFFEISEN" {
		httpx.Error(w, http.StatusConflict, "payment is not configured for Raiffeisen")
		return
	}
	if status != "PENDING" {
		httpx.Error(w, http.StatusConflict, "payment is no longer pending")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not acknowledge payment")
		return
	}
	if redirectURL != "" {
		httpx.JSON(w, http.StatusOK, map[string]string{"redirectUrl": redirectURL, "sessionId": sessionID})
		return
	}
	if providerState == "UNCERTAIN" || providerState == "CREATING_ORDER" || providerState == "CREATING_SESSION" {
		httpx.Error(w, http.StatusConflict, "payment session requires merchant reconciliation")
		return
	}
	var data contracts.PaymentRequestedData
	if err := json.Unmarshal(payload, &data); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "stored payment details are invalid")
		return
	}
	sessionPayload, err := a.raiAccept.createOrderPayload(data)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "stored payment details are invalid")
		return
	}

	token, err := a.raiAccept.accessToken(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusBadGateway, "could not authenticate with Raiffeisen")
		return
	}
	if providerOrderID == "" {
		if providerState != "NOT_STARTED" {
			httpx.Error(w, http.StatusConflict, "payment session requires merchant reconciliation")
			return
		}
		if !a.transitionProviderState(r.Context(), orderID, "NOT_STARTED", "CREATING_ORDER") {
			httpx.Error(w, http.StatusConflict, "payment state changed; retry the request")
			return
		}
		providerOrderID, _, err = a.raiAccept.createOrder(r.Context(), data, token)
		if err != nil {
			a.setProviderState(r.Context(), orderID, "CREATING_ORDER", raiAcceptOrderFailureState(err))
			httpx.Error(w, http.StatusBadGateway, "could not create Raiffeisen payment")
			return
		}
		if providerOrderID == "" {
			a.setProviderState(r.Context(), orderID, "CREATING_ORDER", "UNCERTAIN")
			httpx.Error(w, http.StatusBadGateway, "Raiffeisen returned an invalid payment")
			return
		}
		tag, err := a.db.Exec(r.Context(), `UPDATE payments SET provider_order_id=$2,provider_state='ORDER_CREATED',updated_at=now()
			WHERE order_id=$1 AND status='PENDING' AND provider_state='CREATING_ORDER'`, orderID, providerOrderID)
		if err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not save Raiffeisen payment reference")
			return
		}
		if tag.RowsAffected() != 1 {
			httpx.Error(w, http.StatusConflict, "payment state changed; contact support")
			return
		}
		providerState = "ORDER_CREATED"
	}

	if providerState != "ORDER_CREATED" && providerOrderID != "" {
		httpx.Error(w, http.StatusConflict, "payment session requires merchant reconciliation")
		return
	}
	if !a.transitionProviderState(r.Context(), orderID, "ORDER_CREATED", "CREATING_SESSION") {
		httpx.Error(w, http.StatusConflict, "payment state changed; retry the request")
		return
	}
	session, err := a.raiAccept.createPaymentSession(r.Context(), token, providerOrderID, sessionPayload)
	if err != nil {
		a.setProviderState(r.Context(), orderID, "CREATING_SESSION", raiAcceptSessionFailureState(err))
		httpx.Error(w, http.StatusBadGateway, "could not create Raiffeisen checkout session")
		return
	}
	tag, err := a.db.Exec(r.Context(), `UPDATE payments SET provider_session_id=$2,provider_redirect_url=$3,
		provider_state='SESSION_READY',updated_at=now()
		WHERE order_id=$1 AND status='PENDING' AND provider_state='CREATING_SESSION'`,
		orderID, session.SessionID, session.RedirectURL)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not save Raiffeisen checkout session")
		return
	}
	if tag.RowsAffected() != 1 {
		httpx.Error(w, http.StatusConflict, "payment state changed; contact support")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"redirectUrl": session.RedirectURL, "sessionId": session.SessionID})
}

func raiAcceptOrderFailureState(err error) string {
	var apiErr *raiAcceptAPIError
	if errors.As(err, &apiErr) && !apiErr.ambiguous {
		return "NOT_STARTED"
	}
	return "UNCERTAIN"
}

func raiAcceptSessionFailureState(err error) string {
	var apiErr *raiAcceptAPIError
	if errors.As(err, &apiErr) && !apiErr.ambiguous {
		return "ORDER_CREATED"
	}
	return "UNCERTAIN"
}

func (a *app) transitionProviderState(ctx context.Context, orderID, from, to string) bool {
	tag, err := a.db.Exec(ctx, `UPDATE payments SET provider_state=$3,updated_at=now()
		WHERE order_id=$1 AND status='PENDING' AND provider_state=$2`, orderID, from, to)
	return err == nil && tag.RowsAffected() == 1
}

func (a *app) setProviderState(ctx context.Context, orderID, from, to string) {
	if _, err := a.db.Exec(ctx, `UPDATE payments SET provider_state=$3,updated_at=now()
		WHERE order_id=$1 AND status='PENDING' AND provider_state=$2`, orderID, from, to); err != nil {
		log.Printf("could not update payment provider state for order %s", orderID)
	}
}

func (a *app) raiAcceptWebhook(w http.ResponseWriter, r *http.Request) {
	if !a.raiAccept.ready() {
		httpx.Error(w, http.StatusServiceUnavailable, "Raiffeisen payments are not configured")
		return
	}
	var notification struct {
		Order struct {
			OrderIdentification string `json:"orderIdentification"`
		} `json:"order"`
		Transaction struct {
			TransactionID string `json:"transactionId"`
		} `json:"transaction"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&notification); err != nil ||
		notification.Order.OrderIdentification == "" || notification.Transaction.TransactionID == "" {
		httpx.Error(w, http.StatusBadRequest, "invalid Raiffeisen notification")
		return
	}
	var orderID, status string
	var amountMinor int64
	var currency string
	err := a.db.QueryRow(r.Context(), `SELECT order_id,status,amount_minor,currency
		FROM payments WHERE provider_order_id=$1`, notification.Order.OrderIdentification).
		Scan(&orderID, &status, &amountMinor, &currency)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "payment not found")
		return
	}
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read payment")
		return
	}
	details, err := a.raiAccept.verifyTransaction(r.Context(), notification.Order.OrderIdentification, notification.Transaction.TransactionID)
	if err != nil {
		httpx.Error(w, http.StatusBadGateway, "could not verify Raiffeisen transaction")
		return
	}
	transaction := details.Transaction
	if details.Order.Invoice.MerchantOrderReference != orderID ||
		!strings.EqualFold(details.Order.Invoice.Currency, currency) ||
		!raiAcceptAmountMatches(details.Order.Invoice.Amount, amountMinor) {
		httpx.Error(w, http.StatusConflict, "Raiffeisen transaction does not match the payment")
		return
	}
	newNotification, err := a.recordProviderNotification(r.Context(), "raiaccept",
		providerNotificationKey("raiaccept", notification.Order.OrderIdentification, transaction.TransactionID))
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not acknowledge Raiffeisen notification")
		return
	}
	if !newNotification {
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "accepted"})
		return
	}
	if strings.ToUpper(transaction.TransactionType) == "REFUND" {
		var refundID, paymentID string
		var refundAmount int64
		err := a.db.QueryRow(r.Context(), `SELECT r.id,r.payment_id,r.amount_minor
			FROM refunds r WHERE r.order_id=$1 AND r.provider_reference=$2
			ORDER BY r.requested_at DESC LIMIT 1`, orderID, transaction.TransactionID).
			Scan(&refundID, &paymentID, &refundAmount)
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.Error(w, http.StatusNotFound, "refund not found")
			return
		}
		if err != nil {
			httpx.Error(w, http.StatusServiceUnavailable, "could not read refund")
			return
		}
		if !strings.EqualFold(transaction.TransactionCurrency, currency) ||
			!raiAcceptAmountMatches(transaction.TransactionAmount, refundAmount) {
			httpx.Error(w, http.StatusConflict, "Raiffeisen refund does not match")
			return
		}
		switch strings.ToUpper(transaction.Status) {
		case "SUCCESS", "PAID":
			a.completeRefund(r.Context(), orderID, paymentID, refundID, transaction.TransactionID, refundAmount, amountMinor, currency)
			httpx.JSON(w, http.StatusOK, map[string]string{"status": "refunded"})
		case "FAILED", "CANCELED", "ABANDONED":
			a.updateRefundState(r.Context(), orderID, refundID, "FAILED", transaction.TransactionID)
			httpx.JSON(w, http.StatusOK, map[string]string{"status": "refund_failed"})
		default:
			a.updateRefundState(r.Context(), orderID, refundID, "PROCESSING", transaction.TransactionID)
			httpx.JSON(w, http.StatusAccepted, map[string]string{"status": "refund_pending"})
		}
		return
	}
	switch strings.ToUpper(transaction.Status) {
	case "SUCCESS", "PAID":
		if strings.ToUpper(transaction.TransactionType) != "PURCHASE" ||
			!strings.EqualFold(transaction.TransactionCurrency, currency) ||
			!raiAcceptAmountMatches(transaction.TransactionAmount, amountMinor) {
			httpx.Error(w, http.StatusConflict, "Raiffeisen capture does not match the payment")
			return
		}
		a.capturePayment(w, r, orderID, transaction.TransactionID, true)
	case "FAILED", "CANCELED", "ABANDONED":
		_, err := a.db.Exec(r.Context(), "UPDATE payments SET status='FAILED',updated_at=now() WHERE order_id=$1 AND status='PENDING'", orderID)
		if err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not update payment")
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "failed"})
	default:
		httpx.JSON(w, http.StatusAccepted, map[string]string{"status": "pending"})
	}
}
func captureDecision(status, providerState string, orderClosed bool, storedReference, incomingReference string) (apply, duplicate, compensationRequired bool) {
	if status == "PENDING" || status == "AUTHORIZED" {
		return true, false, orderClosed
	}
	if status == "FAILED" && orderClosed {
		return true, false, true
	}
	if status == "CAPTURED" && storedReference != "" && storedReference == incomingReference {
		return false, true, providerState == "REFUND_REQUIRED"
	}
	return false, false, false
}
func verifySignature(secret, orderID, providerReference, signature string) bool {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(orderID + "." + providerReference))
	return hmac.Equal([]byte(fmt.Sprintf("%x", mac.Sum(nil))), []byte(signature))
}
func relay(c context.Context, d *pgxpool.Pool, b []string) {
	eventbus.RunOutboxRelay(c, d, b)
}
