package main

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopclass/commerce/platform/httpx"
)

const (
	// minBoughtTogetherOrders: a pair is recommended only once this many
	// different paid orders contained both products.
	minBoughtTogetherOrders = 2
	maxBoughtTogetherInputs = 20
	maxBoughtTogetherLimit  = 12
	coPurchaseRetention     = 365 * 24 * time.Hour
)

// recordCoPurchases counts every pair of different products in a newly paid
// order, in both directions, inside the order's analytics transaction.
func recordCoPurchases(ctx context.Context, tx pgx.Tx, orderID string, paidAt time.Time) error {
	_, err := tx.Exec(ctx, `INSERT INTO analytics_co_purchases(product_id,other_id,orders,last_at)
		SELECT DISTINCT a.product_id,b.product_id,1,$2::timestamptz
		FROM analytics_purchase_lines a
		JOIN analytics_purchase_lines b ON b.order_id=a.order_id AND b.product_id<>a.product_id
		WHERE a.order_id=$1
		ON CONFLICT(product_id,other_id) DO UPDATE SET
			orders=analytics_co_purchases.orders+1,
			last_at=GREATEST(analytics_co_purchases.last_at,EXCLUDED.last_at)`, orderID, paidAt)
	return err
}

type boughtTogether struct {
	ProductID string `json:"productId"`
	Orders    int64  `json:"orders"`
}

// boughtTogether answers GET /v1/analytics/bought-together?productIds=a,b&limit=4:
// the products most often in the same paid orders as the given ones (a
// product page passes one, a cart its lines), never the given ones
// themselves, each from at least minBoughtTogetherOrders orders.
func (a *app) boughtTogether(w http.ResponseWriter, r *http.Request) {
	ids := []string{}
	seen := map[string]bool{}
	for _, id := range strings.Split(r.URL.Query().Get("productIds"), ",") {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		if len(id) > 160 {
			httpx.Error(w, http.StatusBadRequest, "product IDs are at most 160 characters")
			return
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 || len(ids) > maxBoughtTogetherInputs {
		httpx.Error(w, http.StatusBadRequest, "provide 1 to 20 productIds")
		return
	}
	limit := 4
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > maxBoughtTogetherLimit {
			httpx.Error(w, http.StatusBadRequest, "limit must be between 1 and 12")
			return
		}
		limit = parsed
	}
	rows, err := a.db.Query(r.Context(), `SELECT other_id,sum(orders)::bigint AS orders FROM analytics_co_purchases
		WHERE product_id = ANY($1) AND NOT other_id = ANY($1) AND orders >= $2
		GROUP BY other_id ORDER BY orders DESC, max(last_at) DESC, other_id LIMIT $3`,
		ids, minBoughtTogetherOrders, limit)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read recommendations")
		return
	}
	defer rows.Close()
	items := []boughtTogether{}
	for rows.Next() {
		var item boughtTogether
		if err := rows.Scan(&item.ProductID, &item.Orders); err != nil {
			httpx.Error(w, http.StatusServiceUnavailable, "could not read recommendations")
			return
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read recommendations")
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}
