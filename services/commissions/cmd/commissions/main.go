package main

import (
	"context"
	"embed"
	"encoding/json"
	"log"
	"net/http"
	"os"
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

type entry struct {
	ID              string `json:"id"`
	OrderID         string `json:"orderId"`
	SellerID        string `json:"sellerId"`
	GrossMinor      int64  `json:"grossMinor"`
	CommissionMinor int64  `json:"commissionMinor"`
	PayableMinor    int64  `json:"payableMinor"`
	Currency        string `json:"currency"`
	RuleVersion     string `json:"ruleVersion"`
	State           string `json:"state,omitempty"`
	ReversedMinor   int64  `json:"reversedMinor"`
}

type service struct{ db *pgxpool.Pool }

func main() {
	httpx.RefuseDevelopmentSecrets()
	ctx, stop := httpx.NewSignalContext()
	defer stop()
	db := connect(ctx)
	defer db.Close()
	if err := migrate.Apply(ctx, db, migrations, "migrations"); err != nil {
		log.Fatal(err)
	}
	s := &service{db: db}
	brokers := strings.Split(required("KAFKA_BOOTSTRAP_SERVERS"), ",")
	go relay(ctx, db, brokers)
	go consume(ctx, s, brokers)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) { httpx.JSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /readyz", s.health)
	mux.HandleFunc("GET /v1/commissions", s.list)
	if err := httpx.Serve(ctx, httpx.NewServer(":8097", httpx.Correlation(principal.Protect(httpx.WithPoolAndOutboxMetrics(mux, os.Getenv("METRICS_TOKEN"), db))))); err != nil {
		log.Fatal(err)
	}
}

func required(key string) string {
	value := os.Getenv(key)
	if value == "" {
		log.Fatalf("%s is required", key)
	}
	return value
}

func connect(ctx context.Context) *pgxpool.Pool {
	pool, err := dbx.NewPool(ctx, required("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	for deadline := time.Now().Add(45 * time.Second); time.Now().Before(deadline); time.Sleep(time.Second) {
		if dbx.Ping(ctx, pool) == nil {
			return pool
		}
	}
	pool.Close()
	log.Fatal("commissions database is unavailable")
	return nil
}

func (s *service) health(w http.ResponseWriter, r *http.Request) {
	if dbx.Ping(r.Context(), s.db) != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	httpx.JSON(w, 200, map[string]string{"status": "ok"})
}

func (s *service) list(w http.ResponseWriter, r *http.Request) {
	if !httpx.IsPlatformAdmin(r.Header.Get("X-Principal-Role")) {
		httpx.Error(w, 403, "administrator role is required")
		return
	}
	rows, err := s.db.Query(r.Context(),
		`SELECT id,order_id,seller_id,gross_minor,commission_minor,payable_minor,currency,rule_version,state,reversed_minor
		 FROM commission_entries ORDER BY created_at DESC LIMIT 100`)
	if err != nil {
		httpx.Error(w, 500, "could not read commission entries")
		return
	}
	defer rows.Close()
	results := []entry{}
	for rows.Next() {
		var result entry
		if rows.Scan(&result.ID, &result.OrderID, &result.SellerID, &result.GrossMinor,
			&result.CommissionMinor, &result.PayableMinor, &result.Currency, &result.RuleVersion,
			&result.State, &result.ReversedMinor) != nil {
			httpx.Error(w, 500, "could not decode commission entries")
			return
		}
		results = append(results, result)
	}
	if err := rows.Err(); err != nil {
		httpx.Error(w, 500, "could not read commission entries")
		return
	}
	httpx.JSON(w, 200, map[string]any{"items": results, "count": len(results)})
}

func consume(ctx context.Context, s *service, brokers []string) {
	go func() {
		err := eventbus.Consume(ctx, brokers, "commerce.payments.v1", "commissions-refunds-v1",
			func(ctx context.Context, raw []byte) error {
				var event contracts.Event[contracts.PaymentRefundedData]
				if err := json.Unmarshal(raw, &event); err != nil {
					return err
				}
				if event.Type != contracts.PaymentRefunded {
					return nil
				}
				return s.reverseForRefund(ctx, event)
			})
		if err != nil {
			log.Printf("commissions refund consumer stopped: %v", err)
		}
	}()
	err := eventbus.Consume(ctx, brokers, "commerce.orders.v1", "commissions-orders-v1",
		func(ctx context.Context, raw []byte) error {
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
				return s.recordOrderLines(ctx, event)
			case contracts.OrderPaid:
				var event contracts.Event[contracts.OrderPaidData]
				if err := json.Unmarshal(raw, &event); err != nil {
					return err
				}
				return s.accrue(ctx, event.ID, event.CorrelationID, event.Data.OrderID)
			case contracts.OrderCancelled, contracts.OrderFailed, contracts.OrderPaymentCompensationRequired:
				var event contracts.Event[struct {
					OrderID string `json:"orderId"`
				}]
				if err := json.Unmarshal(raw, &event); err != nil {
					return err
				}
				return s.voidUnpaid(ctx, event.ID, event.Data.OrderID)
			default:
				return nil
			}
		})
	if err != nil {
		log.Printf("commissions consumer stopped: %v", err)
	}
}

// claim records an event in the inbox; false means it was already processed.
func claim(ctx context.Context, tx pgx.Tx, eventID string) (bool, error) {
	tag, err := tx.Exec(ctx, `INSERT INTO processed_events(event_id) VALUES($1) ON CONFLICT DO NOTHING`, eventID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// recordOrderLines snapshots each seller's share at placement. Nothing is
// payable yet: an unpaid order must never create seller balance.
func (s *service) recordOrderLines(ctx context.Context, event contracts.Event[contracts.OrderPlacedData]) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	fresh, err := claim(ctx, tx, event.ID)
	if err != nil {
		return err
	}
	if !fresh {
		return tx.Commit(ctx)
	}
	shipping := shippingBySeller(event.Data)
	for sellerID, gross := range grossBySeller(event.Data) {
		commission, payable := split(gross)
		// The seller ships the parcel, so the delivery fee is passed through
		// to them without commission.
		payable += shipping[sellerID]
		if _, err := tx.Exec(ctx,
			`INSERT INTO commission_entries(id,order_id,seller_id,gross_minor,commission_minor,payable_minor,currency,rule_version,state,order_total_minor)
			 VALUES($1,$2,$3,$4,$5,$6,$7,$8,'AWAITING_PAYMENT',$9) ON CONFLICT(order_id,seller_id) DO NOTHING`,
			ids.New(), event.Data.OrderID, sellerID, gross, commission, payable,
			strings.ToUpper(event.Data.Currency), ruleVersion, event.Data.TotalMinor); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

const ruleVersion = "V1-10PCT"

// commissionPercent is the platform's flat commission on each sale. The
// seller terms state the same figure (web/app/business.json
// sellerTerms.commissionPercent).
const commissionPercent = 10

// split applies the flat commission rule.
func split(gross int64) (commission, payable int64) {
	commission = gross * commissionPercent / 100
	return commission, gross - commission
}

// accrue makes a paid order's seller shares payable and tells settlements.
func (s *service) accrue(ctx context.Context, eventID, correlationID, orderID string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	fresh, err := claim(ctx, tx, eventID)
	if err != nil {
		return err
	}
	if !fresh {
		return tx.Commit(ctx)
	}
	rows, err := tx.Query(ctx, `UPDATE commission_entries SET state='ACCRUED'
		WHERE order_id=$1 AND state='AWAITING_PAYMENT'
		RETURNING id,seller_id,gross_minor,commission_minor,payable_minor,currency,rule_version`, orderID)
	if err != nil {
		return err
	}
	accrued := []entry{}
	for rows.Next() {
		var item entry
		if err := rows.Scan(&item.ID, &item.SellerID, &item.GrossMinor, &item.CommissionMinor,
			&item.PayableMinor, &item.Currency, &item.RuleVersion); err != nil {
			rows.Close()
			return err
		}
		accrued = append(accrued, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, item := range accrued {
		out := contracts.NewEvent(ctx, contracts.CommissionCalculated, "commissions", "order", orderID,
			correlationID, eventID, contracts.CommissionData{
				EntryID: item.ID, OrderID: orderID, SellerID: item.SellerID,
				GrossMinor: item.GrossMinor, CommissionMinor: item.CommissionMinor, PayableMinor: item.PayableMinor,
				Currency: item.Currency, RuleVersion: item.RuleVersion,
			}, time.Now().UTC())
		if err := queue(ctx, tx, out.ID, out.Key, out, out.OccurredAt); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// voidUnpaid discards shares of orders that ended without payment.
func (s *service) voidUnpaid(ctx context.Context, eventID, orderID string) error {
	if orderID == "" {
		return nil
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	fresh, err := claim(ctx, tx, eventID)
	if err != nil {
		return err
	}
	if !fresh {
		return tx.Commit(ctx)
	}
	if _, err := tx.Exec(ctx, `UPDATE commission_entries SET state='VOID' WHERE order_id=$1 AND state='AWAITING_PAYMENT'`, orderID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// reverseForRefund claws back seller payable in proportion to the refund. A
// refund that leaves nothing captured reverses everything that remains.
func (s *service) reverseForRefund(ctx context.Context, event contracts.Event[contracts.PaymentRefundedData]) error {
	data := event.Data
	if data.OrderID == "" || data.AmountMinor <= 0 {
		return nil
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	fresh, err := claim(ctx, tx, event.ID)
	if err != nil {
		return err
	}
	if !fresh {
		return tx.Commit(ctx)
	}
	rows, err := tx.Query(ctx, `SELECT id,seller_id,payable_minor,reversed_minor,order_total_minor,currency
		FROM commission_entries WHERE order_id=$1 AND state='ACCRUED' ORDER BY seller_id FOR UPDATE`, data.OrderID)
	if err != nil {
		return err
	}
	type accrued struct {
		id, sellerID, currency        string
		payable, reversed, orderTotal int64
	}
	items := []accrued{}
	for rows.Next() {
		var item accrued
		if err := rows.Scan(&item.id, &item.sellerID, &item.payable, &item.reversed, &item.orderTotal, &item.currency); err != nil {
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
		amount := reversalAmount(item.payable, item.reversed, item.orderTotal, data.AmountMinor, data.RemainingMinor <= 0)
		if amount <= 0 {
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE commission_entries SET reversed_minor=reversed_minor+$2 WHERE id=$1`, item.id, amount); err != nil {
			return err
		}
		out := contracts.NewEvent(ctx, contracts.CommissionReversed, "commissions", "order", data.OrderID,
			event.CorrelationID, event.ID, contracts.CommissionReversalData{
				ReversalID: ids.New(), EntryID: item.id, OrderID: data.OrderID, SellerID: item.sellerID,
				AmountMinor: amount, Currency: item.currency, Reason: "payment_refunded",
			}, time.Now().UTC())
		if err := queue(ctx, tx, out.ID, out.Key, out, out.OccurredAt); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// reversalAmount is the payable to claw back for one seller entry.
func reversalAmount(payable, alreadyReversed, orderTotal, refundMinor int64, fullRefund bool) int64 {
	remaining := payable - alreadyReversed
	if remaining <= 0 {
		return 0
	}
	if fullRefund || orderTotal <= 0 {
		return remaining
	}
	amount := payable * refundMinor / orderTotal
	if amount > remaining {
		return remaining
	}
	return amount
}

func queue(ctx context.Context, tx pgx.Tx, id, key string, event any, occurredAt time.Time) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)`,
		id, "commerce.commissions.v1", key, payload, occurredAt)
	return err
}

func relay(ctx context.Context, db *pgxpool.Pool, brokers []string) {
	eventbus.RunOutboxRelay(ctx, db, brokers)
}

// shippingBySeller returns the delivery fee charged for each seller shipment.
func shippingBySeller(data contracts.OrderPlacedData) map[string]int64 {
	out := map[string]int64{}
	if data.Breakdown == nil {
		return out
	}
	for _, line := range data.Breakdown.Shipping {
		if line.FeeMinor > 0 {
			out[line.MerchantID] += line.FeeMinor
		}
	}
	return out
}

// grossBySeller totals each seller's merchandise in minor units. Legacy events
// without line snapshots use the order total so integer division cannot drop
// a remainder.
func grossBySeller(data contracts.OrderPlacedData) map[string]int64 {
	aggregate := map[string]int64{}
	if len(data.Lines) == 0 {
		if data.TotalMinor > 0 {
			aggregate["shopclass"] = data.TotalMinor
		}
		return aggregate
	}
	for _, line := range data.Lines {
		if line.Quantity <= 0 || line.UnitPriceMinor < 0 {
			continue
		}
		sellerID := line.MerchantID
		if sellerID == "" {
			sellerID = "shopclass"
		}
		aggregate[sellerID] += line.UnitPriceMinor * int64(line.Quantity)
	}
	return aggregate
}
