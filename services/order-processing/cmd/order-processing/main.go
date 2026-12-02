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

type app struct{ db *pgxpool.Pool }

func main() {
	httpx.RefuseDevelopmentSecrets()
	ctx, stop := httpx.NewSignalContext()
	defer stop()
	db := connect(ctx)
	defer db.Close()
	if err := migrate.Apply(ctx, db, migrations, "migrations"); err != nil {
		log.Fatal(err)
	}
	a := &app{db: db}
	brokers := strings.Split(requiredEnv("KAFKA_BOOTSTRAP_SERVERS"), ",")
	go relay(ctx, db, brokers)
	go consumeInventory(ctx, a, brokers)
	go consumeOrders(ctx, a, brokers)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.health)
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) { httpx.JSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /readyz", a.health)
	mux.HandleFunc("GET /v1/order-workflows/{id}", a.get)
	slog.Info("order processing listening", "address", ":8086")
	if err := httpx.Serve(ctx, httpx.NewServer(":8086", httpx.Correlation(principal.Protect(httpx.WithPoolAndOutboxMetrics(mux, os.Getenv("METRICS_TOKEN"), db))))); err != nil {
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
	if err = dbx.Ping(ctx, pool); err != nil {
		pool.Close()
		log.Fatal(err)
	}
	return pool
}

func (a *app) health(w http.ResponseWriter, r *http.Request) {
	if dbx.Ping(r.Context(), a.db) != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	httpx.JSON(w, 200, map[string]string{"status": "ok"})
}

func (a *app) get(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, 401, "authenticated customer is required")
		return
	}
	var status, failure string
	if a.db.QueryRow(r.Context(), "SELECT status,COALESCE(failure_reason,'') FROM order_workflows WHERE order_id=$1 AND customer_id=$2", r.PathValue("id"), customerID).Scan(&status, &failure) != nil {
		httpx.Error(w, 404, "order workflow not found")
		return
	}
	httpx.JSON(w, 200, map[string]string{"orderId": r.PathValue("id"), "customerId": customerID, "status": status, "failureReason": failure})
}

func consumeOrders(ctx context.Context, a *app, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.orders.v1", "order-processing-orders-v1", func(ctx context.Context, raw []byte) error {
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
			return a.transition(ctx, event.ID, event.CorrelationID, event.Data.OrderID, event.Data.CustomerID, "PROCESSING", "")
		case contracts.OrderCancelled:
			var event contracts.Event[contracts.OrderCancelledData]
			if err := json.Unmarshal(raw, &event); err != nil {
				return err
			}
			return a.transition(ctx, event.ID, event.CorrelationID, event.Data.OrderID, event.Data.CustomerID, "CANCELLED", "")
		case contracts.OrderFailed:
			var event contracts.Event[contracts.OrderFailedData]
			if err := json.Unmarshal(raw, &event); err != nil {
				return err
			}
			return a.transition(ctx, event.ID, event.CorrelationID, event.Data.OrderID, event.Data.CustomerID, "FAILED", event.Data.Reason)
		case contracts.OrderPaid:
			var event contracts.Event[contracts.OrderPaidData]
			if err := json.Unmarshal(raw, &event); err != nil {
				return err
			}
			return a.transition(ctx, event.ID, event.CorrelationID, event.Data.OrderID, event.Data.CustomerID, "READY_FOR_FULFILMENT", "")
		case contracts.OrderConfirmed:
			var event contracts.Event[contracts.OrderConfirmedData]
			if err := json.Unmarshal(raw, &event); err != nil {
				return err
			}
			return a.transition(ctx, event.ID, event.CorrelationID, event.Data.OrderID, event.Data.CustomerID, "READY_FOR_FULFILMENT", "")
		case contracts.OrderPaymentCompensationRequired:
			var event contracts.Event[contracts.OrderPaymentCompensationRequiredData]
			if err := json.Unmarshal(raw, &event); err != nil {
				return err
			}
			return a.transition(ctx, event.ID, event.CorrelationID, event.Data.OrderID, "", "REFUND_REQUIRED", event.Data.Reason)
		default:
			return nil
		}
	})
	if err != nil {
		slog.Error("order workflow consumer stopped", "error", err)
	}
}

func consumeInventory(ctx context.Context, a *app, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.inventory.v1", "order-processing-inventory-v1", func(ctx context.Context, raw []byte) error {
		var event contracts.Event[contracts.ReservationData]
		if err := json.Unmarshal(raw, &event); err != nil {
			return err
		}
		if event.Type == contracts.InventoryReservationMade {
			return a.transition(ctx, event.ID, event.CorrelationID, event.Data.OrderID, "", "AWAITING_PAYMENT", "")
		}
		return nil
	})
	if err != nil {
		slog.Error("inventory workflow consumer stopped", "error", err)
	}
}

func (a *app) transition(ctx context.Context, eventID, correlationID, orderID, customerID, status, failureReason string) error {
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
	// The first event for an order inserts its workflow row. Events from the
	// orders and inventory topics arrive concurrently, and SELECT ... FOR
	// UPDATE cannot lock a row that does not exist yet, so the insert must not
	// fail when another consumer created the row first: on conflict, lock that
	// row and apply this event as an ordinary transition.
	inserted, err := tx.Exec(ctx,
		`INSERT INTO order_workflows(order_id,customer_id,status,failure_reason) VALUES($1,$2,$3,NULLIF($4,''))
		ON CONFLICT (order_id) DO NOTHING`,
		orderID, customerID, status, failureReason)
	if err != nil {
		return err
	}
	changed := inserted.RowsAffected() == 1
	if !changed {
		var current, storedCustomerID string
		if err := tx.QueryRow(ctx, "SELECT status,customer_id FROM order_workflows WHERE order_id=$1 FOR UPDATE", orderID).
			Scan(&current, &storedCustomerID); err != nil {
			return err
		}
		if customerID == "" {
			customerID = storedCustomerID
		}
		next := nextWorkflowStatus(current, status)
		if next != current {
			_, err = tx.Exec(ctx, `UPDATE order_workflows SET status=$2,
				failure_reason=COALESCE(NULLIF($3,''),failure_reason),
				customer_id=CASE WHEN $4='' THEN customer_id ELSE $4 END,updated_at=now()
				WHERE order_id=$1`, orderID, next, failureReason, customerID)
			changed = err == nil
		} else if customerID != "" {
			_, err = tx.Exec(ctx, `UPDATE order_workflows SET customer_id=$2,updated_at=now()
				WHERE order_id=$1 AND customer_id=''`, orderID, customerID)
		}
	}
	if err != nil {
		return err
	}
	if !changed {
		return tx.Commit(ctx)
	}
	eventType := contracts.OrderProcessingStarted
	if status == "FAILED" || status == "REFUND_REQUIRED" {
		eventType = contracts.OrderProcessingFailed
	}
	event := contracts.Event[contracts.OrderProcessingData]{
		ID: ids.New(), Type: eventType, Version: 1, OccurredAt: time.Now().UTC(),
		CorrelationID: correlationID, Traceparent: contracts.Traceparent(ctx), Key: orderID,
		Data: contracts.OrderProcessingData{OrderID: orderID, CustomerID: customerID, Status: status, FailureReason: failureReason},
	}
	payload, _ := json.Marshal(event)
	if _, err = tx.Exec(ctx, "INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)",
		event.ID, "commerce.order-processing.v1", orderID, payload, event.OccurredAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func nextWorkflowStatus(current, incoming string) string {
	if current == "" {
		return incoming
	}
	switch incoming {
	case "REFUND_REQUIRED":
		if current != "REFUND_REQUIRED" {
			return "REFUND_REQUIRED"
		}
	case "CANCELLED":
		if current != "CANCELLED" && current != "REFUND_REQUIRED" {
			return "CANCELLED"
		}
	case "FAILED":
		if current == "PROCESSING" || current == "AWAITING_PAYMENT" {
			return "FAILED"
		}
	case "READY_FOR_FULFILMENT":
		if current == "PROCESSING" || current == "AWAITING_PAYMENT" {
			return "READY_FOR_FULFILMENT"
		}
	case "AWAITING_PAYMENT":
		if current == "PROCESSING" {
			return "AWAITING_PAYMENT"
		}
	}
	return current
}

func relay(ctx context.Context, db *pgxpool.Pool, brokers []string) {
	eventbus.RunOutboxRelay(ctx, db, brokers)
}
