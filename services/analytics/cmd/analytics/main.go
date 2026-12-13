package main

import (
	"context"
	"embed"
	"encoding/json"
	"log"
	"log/slog"
	"net/http"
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
	"github.com/shopclass/commerce/platform/migrate"
	"github.com/shopclass/commerce/platform/principal"
)

//go:embed migrations/*.sql
var migrations embed.FS

type envelope struct {
	ID            string          `json:"id"`
	Type          string          `json:"type"`
	OccurredAt    time.Time       `json:"occurredAt"`
	CorrelationID string          `json:"correlationId"`
	Key           string          `json:"key"`
	Data          json.RawMessage `json:"data"`
}

type app struct{ db *pgxpool.Pool }

type popularProduct struct {
	ProductID  string `json:"productId"`
	PaidOrders int64  `json:"paidOrders"`
	Units      int64  `json:"units"`
}

type purchaseLine struct {
	ProductID  string
	MerchantID string
	Name       string
	Quantity   int
	// RevenueMinor is the line's gross sales: VAT included, after discounts.
	RevenueMinor int64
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
	topics := []string{"commerce.catalog.v1", "commerce.inventory.v1", "commerce.checkout.v1", "commerce.orders.v1", "commerce.payments.v1", "commerce.order-processing.v1", "commerce.fulfilment.v1", "commerce.invoicing.v1"}
	for _, topic := range topics {
		go consumeTopic(ctx, a, brokers, topic)
	}
	go consumeProductOwners(ctx, a, brokers)
	go consumeAdminActions(ctx, a, brokers)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.health)
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) { httpx.JSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /readyz", a.health)
	mux.HandleFunc("GET /v1/analytics/events", a.list)
	mux.HandleFunc("GET /v1/analytics/popular-products", a.popularProducts)
	mux.HandleFunc("POST /v1/analytics/interactions", a.recordInteraction)
	mux.HandleFunc("GET /v1/analytics/bought-together", a.boughtTogether)
	mux.HandleFunc("GET /v1/seller/analytics", a.sellerInsights)
	mux.HandleFunc("GET /v1/admin/audit", a.adminAudit)
	go a.prunePurchaseData(ctx)
	slog.Info("analytics listening", "address", ":8087")
	if err := httpx.Serve(ctx, httpx.NewServer(":8087", httpx.Correlation(principal.Protect(httpx.WithPoolMetrics(mux, os.Getenv("METRICS_TOKEN"), db))))); err != nil {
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

func consumeTopic(ctx context.Context, a *app, brokers []string, topic string) {
	group := "analytics-" + strings.TrimPrefix(topic, "commerce.")
	err := eventbus.Consume(ctx, brokers, topic, group, func(ctx context.Context, raw []byte) error {
		var event envelope
		if err := json.Unmarshal(raw, &event); err != nil {
			return err
		}
		if event.ID == "" || event.Type == "" || event.Key == "" {
			return nil
		}
		return a.recordEvent(ctx, topic, raw, event)
	})
	if err != nil {
		slog.Error("analytics consumer stopped", "topic", topic, "error", err)
	}
}

func (a *app) recordEvent(ctx context.Context, topic string, raw []byte, event envelope) error {
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx,
		"INSERT INTO analytics_events(event_id,event_type,topic,aggregate_key,correlation_id,occurred_at) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(event_id) DO NOTHING",
		event.ID, event.Type, topic, event.Key, event.CorrelationID, event.OccurredAt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}

	if topic == "commerce.orders.v1" {
		switch event.Type {
		case contracts.OrderPlaced:
			var placed contracts.Event[contracts.OrderPlacedData]
			if err := json.Unmarshal(raw, &placed); err != nil {
				return err
			}
			orderID := placed.Data.OrderID
			if orderID == "" {
				orderID = event.Key
			}
			for _, line := range purchaseLines(placed.Data.Lines) {
				if _, err := tx.Exec(ctx, `INSERT INTO analytics_purchase_lines
					(order_id,product_id,merchant_id,quantity,recorded_at,revenue_minor)
					VALUES($1,$2,$3,$4,$5,$6)
					ON CONFLICT(order_id,product_id) DO UPDATE SET
						merchant_id=EXCLUDED.merchant_id,quantity=EXCLUDED.quantity,revenue_minor=EXCLUDED.revenue_minor`,
					orderID, line.ProductID, line.MerchantID, line.Quantity, event.OccurredAt, line.RevenueMinor); err != nil {
					return err
				}
				// A sold product's shop, also for listings published before
				// seller statistics existed.
				if err := upsertProduct(ctx, tx, line.ProductID, line.MerchantID, line.Name); err != nil {
					return err
				}
			}
		case contracts.OrderPaid:
			var paid contracts.Event[contracts.OrderPaidData]
			if err := json.Unmarshal(raw, &paid); err != nil {
				return err
			}
			orderID := paid.Data.OrderID
			if orderID == "" {
				orderID = event.Key
			}
			tag, err := tx.Exec(ctx, `INSERT INTO analytics_paid_orders(order_id,paid_at)
				VALUES($1,$2) ON CONFLICT(order_id) DO NOTHING`, orderID, event.OccurredAt)
			if err != nil {
				return err
			}
			if tag.RowsAffected() > 0 {
				if _, err := tx.Exec(ctx, `INSERT INTO analytics_product_interest_daily
					(day,product_id,merchant_id,paid_orders,units,revenue_minor)
					SELECT ($2::timestamptz AT TIME ZONE 'UTC')::date,product_id,merchant_id,1,quantity,revenue_minor
					FROM analytics_purchase_lines WHERE order_id=$1
					ON CONFLICT(day,product_id,merchant_id) DO UPDATE SET
						paid_orders=analytics_product_interest_daily.paid_orders+EXCLUDED.paid_orders,
						units=analytics_product_interest_daily.units+EXCLUDED.units,
						revenue_minor=analytics_product_interest_daily.revenue_minor+EXCLUDED.revenue_minor`,
					orderID, event.OccurredAt); err != nil {
					return err
				}
				if err := recordCoPurchases(ctx, tx, orderID, event.OccurredAt); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(ctx, "DELETE FROM analytics_purchase_lines WHERE order_id=$1", orderID); err != nil {
				return err
			}
		case contracts.OrderCancelled, contracts.OrderFailed, contracts.OrderPaymentCompensationRequired:
			if _, err := tx.Exec(ctx, "DELETE FROM analytics_purchase_lines WHERE order_id=$1", event.Key); err != nil {
				return err
			}
		}
	}
	return tx.Commit(ctx)
}

func purchaseLines(lines []contracts.OrderLineData) []purchaseLine {
	aggregated := make(map[string]purchaseLine, len(lines))
	for _, line := range lines {
		productID := strings.TrimSpace(line.ProductID)
		merchantID := strings.TrimSpace(line.MerchantID)
		if productID == "" || merchantID == "" || line.Quantity <= 0 {
			continue
		}
		key := productID + "\x00" + merchantID
		entry := aggregated[key]
		entry.ProductID = productID
		entry.MerchantID = merchantID
		if entry.Name == "" {
			entry.Name = strings.TrimSpace(line.Name)
		}
		entry.Quantity += line.Quantity
		entry.RevenueMinor += int64(line.Quantity)*line.UnitPriceMinor - line.DiscountMinor
		aggregated[key] = entry
	}
	out := make([]purchaseLine, 0, len(aggregated))
	for _, line := range aggregated {
		out = append(out, line)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ProductID == out[j].ProductID {
			return out[i].MerchantID < out[j].MerchantID
		}
		return out[i].ProductID < out[j].ProductID
	})
	return out
}

func (a *app) popularProducts(w http.ResponseWriter, r *http.Request) {
	merchantID := strings.TrimSpace(r.URL.Query().Get("merchantId"))
	merchantIDs := make([]string, 0)
	if merchantID != "" {
		merchantIDs = append(merchantIDs, merchantID)
	}
	if rawIDs := r.URL.Query().Get("merchantIds"); rawIDs != "" {
		if merchantID != "" || len(rawIDs) > 12000 {
			httpx.Error(w, http.StatusBadRequest, "provide either merchantId or up to 100 merchantIds")
			return
		}
		for _, rawID := range strings.Split(rawIDs, ",") {
			id := strings.TrimSpace(rawID)
			if id == "" || len(id) > 128 {
				httpx.Error(w, http.StatusBadRequest, "merchantIds must contain valid IDs")
				return
			}
			merchantIDs = append(merchantIDs, id)
		}
	}
	if len(merchantIDs) == 0 || len(merchantIDs) > 100 || len(merchantID) > 128 {
		httpx.Error(w, http.StatusBadRequest, "valid merchantId or up to 100 merchantIds are required")
		return
	}
	limit := 4
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed < 1 || parsed > 20 {
			httpx.Error(w, http.StatusBadRequest, "limit must be between 1 and 20")
			return
		}
		limit = parsed
	}
	query := `SELECT product_id,SUM(paid_orders),SUM(units)
		FROM analytics_product_interest_daily
		WHERE merchant_id = $1 AND day >= CURRENT_DATE - INTERVAL '29 days'
		GROUP BY product_id
		HAVING SUM(paid_orders) >= 5
		ORDER BY SUM(paid_orders) DESC,SUM(units) DESC,product_id ASC
		LIMIT $2`
	var rows pgx.Rows
	var err error
	if merchantID != "" {
		rows, err = a.db.Query(r.Context(), query, merchantID, limit)
	} else {
		rows, err = a.db.Query(r.Context(), `WITH merchant_products AS (
			SELECT merchant_id,product_id,SUM(paid_orders) AS paid_orders,SUM(units) AS units
			FROM analytics_product_interest_daily
			WHERE merchant_id = ANY($1::text[]) AND day >= CURRENT_DATE - INTERVAL '29 days'
			GROUP BY merchant_id,product_id
			HAVING SUM(paid_orders) >= 5
		), ranked_products AS (
			SELECT product_id,paid_orders,units,
				ROW_NUMBER() OVER (PARTITION BY merchant_id ORDER BY paid_orders DESC,units DESC,product_id ASC) AS merchant_rank
			FROM merchant_products
		)
		SELECT product_id,paid_orders,units FROM ranked_products
		WHERE merchant_rank=1
		ORDER BY paid_orders DESC,units DESC,product_id ASC
		LIMIT $2`, merchantIDs, limit)
	}
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read popular products")
		return
	}
	defer rows.Close()
	out := make([]popularProduct, 0, limit)
	for rows.Next() {
		var item popularProduct
		if err := rows.Scan(&item.ProductID, &item.PaidOrders, &item.Units); err != nil {
			httpx.Error(w, http.StatusServiceUnavailable, "could not read popular products")
			return
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read popular products")
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (a *app) prunePurchaseData(ctx context.Context) {
	ticker := time.NewTicker(6 * time.Hour)
	defer ticker.Stop()
	for {
		a.pruneOnce(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// pruneOnce deletes purchase data past its retention. The activity log
// (admin_actions) is never pruned.
func (a *app) pruneOnce(ctx context.Context) {
	_, err := a.db.Exec(ctx, `DELETE FROM analytics_product_interest_daily
		WHERE day < CURRENT_DATE - INTERVAL '29 days'`)
	if err != nil && ctx.Err() == nil {
		slog.Error("could not prune product interest aggregates", "error", err)
	}
	_, err = a.db.Exec(ctx, `DELETE FROM analytics_product_activity_daily
		WHERE day < CURRENT_DATE - INTERVAL '29 days'`)
	if err != nil && ctx.Err() == nil {
		slog.Error("could not prune product activity", "error", err)
	}
	_, err = a.db.Exec(ctx, "DELETE FROM analytics_co_purchases WHERE last_at < $1", time.Now().Add(-coPurchaseRetention))
	if err != nil && ctx.Err() == nil {
		slog.Error("could not prune co-purchases", "error", err)
	}
	_, err = a.db.Exec(ctx, "DELETE FROM analytics_paid_orders WHERE paid_at < now()-INTERVAL '30 days'")
	if err != nil && ctx.Err() == nil {
		slog.Error("could not prune paid order deduplication records", "error", err)
	}
	_, err = a.db.Exec(ctx, "DELETE FROM analytics_purchase_lines WHERE recorded_at < now()-INTERVAL '14 days'")
	if err != nil && ctx.Err() == nil {
		slog.Error("could not prune unpaid order product snapshots", "error", err)
	}
}

func (a *app) list(w http.ResponseWriter, r *http.Request) {
	if !httpx.IsPlatformAdmin(r.Header.Get("X-Principal-Role")) {
		httpx.Error(w, http.StatusForbidden, "administrator role is required")
		return
	}
	rows, err := a.db.Query(r.Context(), "SELECT event_id,event_type,topic,aggregate_key,correlation_id,occurred_at FROM analytics_events ORDER BY occurred_at DESC LIMIT 500")
	if err != nil {
		httpx.Error(w, 500, "could not read analytics")
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, eventType, topic, key, correlationID string
		var occurredAt time.Time
		if err = rows.Scan(&id, &eventType, &topic, &key, &correlationID, &occurredAt); err != nil {
			httpx.Error(w, 500, "could not decode analytics")
			return
		}
		out = append(out, map[string]any{"id": id, "type": eventType, "topic": topic, "key": key, "correlationId": correlationID, "occurredAt": occurredAt})
	}
	httpx.JSON(w, 200, out)
}
