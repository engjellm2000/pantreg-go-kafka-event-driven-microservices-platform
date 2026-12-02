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

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/dbx"
	"github.com/shopclass/commerce/platform/eventbus"
	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/migrate"
	"github.com/shopclass/commerce/platform/principal"
)

//go:embed migrations/*.sql
var migrations embed.FS

const (
	policyVersion     = "rules-v1"
	reviewScore       = 40
	recentOrderLimit  = 4
	reviewItemCount   = 10
	recentOrderWindow = time.Hour
)

type app struct{ db *pgxpool.Pool }

type fraudCase struct {
	OrderID       string    `json:"orderId"`
	TotalMinor    int64     `json:"totalMinor"`
	Currency      string    `json:"currency"`
	ItemCount     int       `json:"itemCount"`
	Score         int       `json:"score"`
	Decision      string    `json:"decision"`
	ReasonCodes   []string  `json:"reasonCodes"`
	PolicyVersion string    `json:"policyVersion"`
	CreatedAt     time.Time `json:"createdAt"`
}

type decisionRequest struct {
	Decision string `json:"decision"`
	Note     string `json:"note"`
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
	a := &app{db: db}
	brokers := strings.Split(requiredEnv("KAFKA_BOOTSTRAP_SERVERS"), ",")
	go eventbus.RunOutboxRelay(ctx, db, brokers)
	go consumeOrders(ctx, a, brokers)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.health)
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", a.health)
	mux.HandleFunc("GET /v1/admin/fraud/cases", a.listCases)
	mux.HandleFunc("POST /v1/admin/fraud/cases/{orderID}/decision", a.resolveCase)
	if err := httpx.Serve(ctx, httpx.NewServer(":8099", httpx.Correlation(principal.Protect(httpx.WithServiceMetrics(
		mux, os.Getenv("METRICS_TOKEN"), db,
		httpx.Gauge{Name: "fraud_review_queue", Help: "Orders waiting for manual fraud review.",
			Query: `SELECT '', count(*)::float8 FROM fraud_assessments WHERE decision='REVIEW'`},
		httpx.Gauge{Name: "fraud_review_oldest_seconds", Help: "Age of the oldest case waiting for review.",
			Query: `SELECT '', COALESCE(EXTRACT(EPOCH FROM now()-min(created_at)),0)::float8 FROM fraud_assessments WHERE decision='REVIEW'`},
	))))); err != nil {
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
	log.Fatal("fraud database is unavailable")
	return nil
}

func (a *app) health(w http.ResponseWriter, r *http.Request) {
	if dbx.Ping(r.Context(), a.db) != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *app) resolveCase(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	var body decisionRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.Error(w, http.StatusBadRequest, "decision must be ALLOW or DENY with a review note")
		return
	}
	body.Decision = strings.ToUpper(strings.TrimSpace(body.Decision))
	body.Note = strings.TrimSpace(body.Note)
	if (body.Decision != "ALLOW" && body.Decision != "DENY") || body.Note == "" || len(body.Note) > 500 {
		httpx.Error(w, http.StatusBadRequest, "decision must be ALLOW or DENY with a review note of at most 500 characters")
		return
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	defer tx.Rollback(r.Context())

	item := fraudCase{OrderID: r.PathValue("orderID")}
	var reasonCodes []byte
	err = tx.QueryRow(r.Context(), `SELECT total_minor,currency,item_count,score,decision,
		reason_codes,policy_version,created_at FROM fraud_assessments
		WHERE order_id=$1 FOR UPDATE`, item.OrderID).Scan(
		&item.TotalMinor, &item.Currency, &item.ItemCount, &item.Score, &item.Decision,
		&reasonCodes, &item.PolicyVersion, &item.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "fraud review case not found")
		return
	}
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load fraud review case")
		return
	}
	if item.Decision != "REVIEW" {
		httpx.Error(w, http.StatusConflict, "fraud case is no longer awaiting review")
		return
	}
	if err := json.Unmarshal(reasonCodes, &item.ReasonCodes); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "stored fraud case reasons are invalid")
		return
	}
	reviewerID := r.Header.Get("X-Customer-ID")
	if reviewerID == "" {
		httpx.Error(w, http.StatusUnauthorized, "authenticated administrator is required")
		return
	}
	reasonCode := "MANUAL_APPROVED"
	if body.Decision == "DENY" {
		reasonCode = "MANUAL_DECLINED"
	}
	item.ReasonCodes = append(item.ReasonCodes, reasonCode)
	reasonPayload, err := json.Marshal(item.ReasonCodes)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not encode review result")
		return
	}
	if _, err = tx.Exec(r.Context(), `UPDATE fraud_assessments
		SET decision=$2,reason_codes=$3,reviewed_by=$4,review_note=$5,updated_at=now()
		WHERE order_id=$1`, item.OrderID, body.Decision, reasonPayload, reviewerID, body.Note); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not save fraud review decision")
		return
	}
	event := contracts.NewEvent(r.Context(), contracts.FraudAssessmentCompleted, "fraud", "order", item.OrderID,
		httpx.CorrelationID(r), "", contracts.FraudAssessmentData{
			OrderID: item.OrderID, Decision: body.Decision, Score: item.Score,
			ReasonCodes: item.ReasonCodes, PolicyVersion: item.PolicyVersion,
		}, time.Now().UTC())
	payload, err := json.Marshal(event)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not encode fraud decision event")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO outbox(id,topic,event_key,payload,occurred_at)
		VALUES($1,'commerce.fraud.v1',$2,$3,$4)`, event.ID, item.OrderID, payload, event.OccurredAt); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not queue fraud decision")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not commit fraud review")
		return
	}
	item.Decision = body.Decision
	httpx.JSON(w, http.StatusOK, item)
}

func requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	role := r.Header.Get("X-Principal-Role")
	if role == "ADMIN" || role == "SUPER_ADMIN" {
		return true
	}
	if role == "" {
		httpx.Error(w, http.StatusUnauthorized, "authenticated administrator is required")
	} else {
		httpx.Error(w, http.StatusForbidden, "administrator access is required")
	}
	return false
}

func consumeOrders(ctx context.Context, a *app, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.orders.v1", "fraud-order-risk-v1",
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
				return a.assessOrder(ctx, event)
			case contracts.OrderCancelled:
				var event contracts.Event[contracts.OrderCancelledData]
				if err := json.Unmarshal(raw, &event); err != nil {
					return err
				}
				return a.closeReviewCase(ctx, event.ID, event.Data.OrderID, "order cancelled")
			case contracts.OrderFailed:
				var event contracts.Event[contracts.OrderFailedData]
				if err := json.Unmarshal(raw, &event); err != nil {
					return err
				}
				return a.closeReviewCase(ctx, event.ID, event.Data.OrderID, "order failed")
			case contracts.OrderPaid:
				var event contracts.Event[contracts.OrderPaidData]
				if err := json.Unmarshal(raw, &event); err != nil {
					return err
				}
				return a.closeReviewCase(ctx, event.ID, event.Data.OrderID, "order paid")
			case contracts.OrderConfirmed:
				var event contracts.Event[contracts.OrderConfirmedData]
				if err := json.Unmarshal(raw, &event); err != nil {
					return err
				}
				return a.closeReviewCase(ctx, event.ID, event.Data.OrderID, "order confirmed")
			default:
				return nil
			}
		})
	if err != nil {
		slog.Error("fraud order consumer stopped", "error", err)
	}
}

func (a *app) closeReviewCase(ctx context.Context, eventID, orderID, reason string) error {
	if eventID == "" || orderID == "" {
		return eventbus.Permanent(errors.New("order closure event is missing its event or order ID"))
	}
	tx, err := a.db.Begin(ctx)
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
	if _, err := tx.Exec(ctx, `UPDATE fraud_assessments SET decision='CLOSED',
		review_note=$2,updated_at=now() WHERE order_id=$1 AND decision='REVIEW'`, orderID, reason); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *app) assessOrder(ctx context.Context, event contracts.Event[contracts.OrderPlacedData]) error {
	data := event.Data
	if event.ID == "" || data.OrderID == "" || data.CustomerID == "" ||
		data.TotalMinor < 0 || len(data.Currency) != 3 {
		return eventbus.Permanent(errors.New("order event is missing valid fraud assessment fields"))
	}
	occurredAt := event.OccurredAt
	if occurredAt.IsZero() {
		return eventbus.Permanent(errors.New("order event is missing occurredAt"))
	}
	lines := data.Lines
	if len(lines) == 0 {
		lines = []contracts.OrderLineData{{ProductID: data.ProductID, Quantity: data.Quantity}}
	}
	itemCount := 0
	for _, line := range lines {
		if line.Quantity < 1 {
			return eventbus.Permanent(errors.New("order event contains an invalid quantity"))
		}
		if itemCount > int(^uint(0)>>1)-line.Quantity {
			return eventbus.Permanent(errors.New("order item count overflows"))
		}
		itemCount += line.Quantity
	}
	if itemCount == 0 {
		return eventbus.Permanent(errors.New("order event has no items"))
	}

	tx, err := a.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, data.CustomerID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO processed_events(event_id) VALUES($1) ON CONFLICT DO NOTHING`, event.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return tx.Commit(ctx)
	}
	var recentOrders int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM fraud_assessments
		WHERE customer_id=$1 AND created_at >= $3 AND created_at < $2`,
		data.CustomerID, occurredAt, occurredAt.Add(-recentOrderWindow)).Scan(&recentOrders); err != nil {
		return err
	}
	score, reasons, decision := evaluateRisk(recentOrders, itemCount)
	reasonPayload, err := json.Marshal(reasons)
	if err != nil {
		return err
	}
	tag, err = tx.Exec(ctx, `INSERT INTO fraud_assessments(order_id,customer_id,total_minor,currency,
		item_count,score,decision,reason_codes,policy_version,created_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) ON CONFLICT(order_id) DO NOTHING`,
		data.OrderID, data.CustomerID, data.TotalMinor, strings.ToUpper(data.Currency), itemCount,
		score, decision, reasonPayload, policyVersion, occurredAt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return tx.Commit(ctx)
	}
	result := contracts.NewEvent(ctx, contracts.FraudAssessmentCompleted, "fraud", "order", data.OrderID,
		event.CorrelationID, event.ID, contracts.FraudAssessmentData{
			OrderID: data.OrderID, Decision: decision, Score: score,
			ReasonCodes: reasons, PolicyVersion: policyVersion,
		}, time.Now().UTC())
	payload, err := json.Marshal(result)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO outbox(id,topic,event_key,payload,occurred_at)
		VALUES($1,'commerce.fraud.v1',$2,$3,$4)`, result.ID, data.OrderID, payload, result.OccurredAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func evaluateRisk(recentOrders, itemCount int) (int, []string, string) {
	score := 0
	reasons := make([]string, 0, 2)
	if recentOrders >= recentOrderLimit {
		score += 60
		reasons = append(reasons, "CUSTOMER_ORDER_VELOCITY")
	}
	if itemCount >= reviewItemCount {
		score += 40
		reasons = append(reasons, "UNUSUAL_ITEM_QUANTITY")
	}
	if score > 100 {
		score = 100
	}
	decision := "ALLOW"
	if score >= reviewScore {
		decision = "REVIEW"
	}
	return score, reasons, decision
}

func (a *app) listCases(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT order_id,total_minor,currency,item_count,score,
		decision,reason_codes,policy_version,created_at
		FROM fraud_assessments WHERE decision='REVIEW'
		ORDER BY created_at,order_id LIMIT 100`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load fraud review cases")
		return
	}
	defer rows.Close()
	cases := make([]fraudCase, 0)
	for rows.Next() {
		var item fraudCase
		var reasonCodes []byte
		if err := rows.Scan(&item.OrderID, &item.TotalMinor, &item.Currency, &item.ItemCount,
			&item.Score, &item.Decision, &reasonCodes, &item.PolicyVersion, &item.CreatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not decode fraud review case")
			return
		}
		if err := json.Unmarshal(reasonCodes, &item.ReasonCodes); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "stored fraud case reasons are invalid")
			return
		}
		cases = append(cases, item)
	}
	if err := rows.Err(); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not read fraud review cases")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": cases, "count": len(cases)})
}
