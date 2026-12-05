package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/eventbus"
	"github.com/shopclass/commerce/platform/httpx"
)

// interactionRequest is one storefront signal: a product page was viewed, or
// the product was added to the cart. The storefront sends each at most once
// per browser session and product.
type interactionRequest struct {
	ProductID string `json:"productId"`
	Kind      string `json:"kind"` // "view" or "cart"
}

// recordInteraction counts a view or an add-to-cart for today. Only products
// the service knows (published listings) are counted, so made-up product IDs
// cannot fill the table.
func (a *app) recordInteraction(w http.ResponseWriter, r *http.Request) {
	var request interactionRequest
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&request) != nil {
		httpx.Error(w, http.StatusBadRequest, "productId and kind are required")
		return
	}
	request.ProductID = strings.TrimSpace(request.ProductID)
	column := map[string]string{"view": "views", "cart": "cart_adds"}[request.Kind]
	if request.ProductID == "" || len(request.ProductID) > 160 || column == "" {
		httpx.Error(w, http.StatusBadRequest, "productId and kind (view or cart) are required")
		return
	}
	_, err := a.db.Exec(r.Context(), `INSERT INTO analytics_product_activity_daily(day,product_id,`+column+`)
		SELECT (now() AT TIME ZONE 'UTC')::date, $1, 1
		WHERE EXISTS (SELECT 1 FROM analytics_products WHERE product_id=$1)
		ON CONFLICT(day,product_id) DO UPDATE SET `+column+`=analytics_product_activity_daily.`+column+`+1`, request.ProductID)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not record interaction")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// consumeProductOwners keeps analytics_products current from ProductPublished.
// It has its own consumer group, so on first start it reads the catalog topic
// from the beginning (30 days of retention) and learns existing listings too.
func consumeProductOwners(ctx context.Context, a *app, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.catalog.v1", "analytics-product-owners", func(ctx context.Context, raw []byte) error {
		var event contracts.Event[contracts.ProductPublishedData]
		if err := json.Unmarshal(raw, &event); err != nil || event.Type != contracts.ProductPublished {
			return nil
		}
		return upsertProduct(ctx, a.db, event.Data.ProductID, event.Data.MerchantID, event.Data.Name)
	})
	if err != nil && ctx.Err() == nil {
		slog.Error("product owner consumer stopped", "error", err)
	}
}

// execer is a pool or a transaction.
type execer interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func upsertProduct(ctx context.Context, db execer, productID, merchantID, name string) error {
	productID, merchantID = strings.TrimSpace(productID), strings.TrimSpace(merchantID)
	if productID == "" || merchantID == "" {
		return nil
	}
	_, err := db.Exec(ctx, `INSERT INTO analytics_products(product_id,merchant_id,name) VALUES($1,$2,$3)
		ON CONFLICT(product_id) DO UPDATE SET merchant_id=EXCLUDED.merchant_id,
			name=CASE WHEN EXCLUDED.name<>'' THEN EXCLUDED.name ELSE analytics_products.name END, updated_at=now()`,
		productID, merchantID, strings.TrimSpace(name))
	return err
}

type listingInsight struct {
	ProductID    string `json:"productId"`
	Name         string `json:"name"`
	Views        int64  `json:"views"`
	CartAdds     int64  `json:"cartAdds"`
	Orders       int64  `json:"orders"`
	Units        int64  `json:"units"`
	RevenueMinor int64  `json:"revenueMinor"`
}

type dailyInsight struct {
	Day          string `json:"day"`
	Views        int64  `json:"views"`
	CartAdds     int64  `json:"cartAdds"`
	Orders       int64  `json:"orders"`
	RevenueMinor int64  `json:"revenueMinor"`
}

// sellerInsights answers GET /v1/seller/analytics?days=7|30 for the signed-in
// seller: views, add-to-cart clicks, paid orders, units and gross sales per
// listing and per day over the last days (UTC, today included).
func (a *app) sellerInsights(w http.ResponseWriter, r *http.Request) {
	days, err := strconv.Atoi(r.URL.Query().Get("days"))
	if r.URL.Query().Get("days") == "" {
		days, err = 30, nil
	}
	if err != nil || (days != 7 && days != 30) {
		httpx.Error(w, http.StatusBadRequest, "days must be 7 or 30")
		return
	}
	sellerID, err := resolveSeller(r)
	if err != nil {
		httpx.Error(w, http.StatusForbidden, err.Error())
		return
	}
	rows, err := a.db.Query(r.Context(), `
		WITH owned AS (SELECT product_id,name FROM analytics_products WHERE merchant_id=$1),
		activity AS (SELECT product_id,sum(views) AS views,sum(cart_adds) AS cart_adds FROM analytics_product_activity_daily
			WHERE day > (now() AT TIME ZONE 'UTC')::date - $2::int AND product_id IN (SELECT product_id FROM owned) GROUP BY product_id),
		sales AS (SELECT product_id,sum(paid_orders) AS orders,sum(units) AS units,sum(revenue_minor) AS revenue FROM analytics_product_interest_daily
			WHERE merchant_id=$1 AND day > (now() AT TIME ZONE 'UTC')::date - $2::int GROUP BY product_id)
		SELECT o.product_id,o.name,COALESCE(a.views,0)::bigint,COALESCE(a.cart_adds,0)::bigint,
			COALESCE(s.orders,0)::bigint,COALESCE(s.units,0)::bigint,COALESCE(s.revenue,0)::bigint
		FROM owned o LEFT JOIN activity a USING(product_id) LEFT JOIN sales s USING(product_id)
		ORDER BY COALESCE(s.revenue,0) DESC, COALESCE(a.views,0) DESC, o.name, o.product_id
		LIMIT 500`, sellerID, days)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read statistics")
		return
	}
	listings := []listingInsight{}
	for rows.Next() {
		var item listingInsight
		if err := rows.Scan(&item.ProductID, &item.Name, &item.Views, &item.CartAdds, &item.Orders, &item.Units, &item.RevenueMinor); err != nil {
			rows.Close()
			httpx.Error(w, http.StatusServiceUnavailable, "could not read statistics")
			return
		}
		listings = append(listings, item)
	}
	rows.Close()
	daily, err := a.dailyInsights(r.Context(), sellerID, days)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read statistics")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"days": days, "listings": listings, "daily": daily})
}

// dailyInsights returns one entry per day of the period, zeros included.
func (a *app) dailyInsights(ctx context.Context, sellerID string, days int) ([]dailyInsight, error) {
	rows, err := a.db.Query(ctx, `
		WITH period AS (SELECT generate_series((now() AT TIME ZONE 'UTC')::date - ($2::int - 1), (now() AT TIME ZONE 'UTC')::date, interval '1 day')::date AS day),
		activity AS (SELECT d.day,sum(d.views) AS views,sum(d.cart_adds) AS cart_adds FROM analytics_product_activity_daily d
			JOIN analytics_products p ON p.product_id=d.product_id AND p.merchant_id=$1 GROUP BY d.day),
		sales AS (SELECT day,sum(paid_orders) AS orders,sum(revenue_minor) AS revenue FROM analytics_product_interest_daily
			WHERE merchant_id=$1 GROUP BY day)
		SELECT to_char(period.day,'YYYY-MM-DD'),COALESCE(a.views,0)::bigint,COALESCE(a.cart_adds,0)::bigint,
			COALESCE(s.orders,0)::bigint,COALESCE(s.revenue,0)::bigint
		FROM period LEFT JOIN activity a USING(day) LEFT JOIN sales s USING(day) ORDER BY period.day`, sellerID, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	daily := []dailyInsight{}
	for rows.Next() {
		var item dailyInsight
		if err := rows.Scan(&item.Day, &item.Views, &item.CartAdds, &item.Orders, &item.RevenueMinor); err != nil {
			return nil, err
		}
		daily = append(daily, item)
	}
	return daily, rows.Err()
}

// resolveSeller asks the sellers service which approved shop the signed-in
// user runs, the way the catalog does; the shop is never taken from the request.
var resolveSeller = func(r *http.Request) (string, error) {
	ownerID := r.Header.Get("X-Customer-ID")
	if ownerID == "" {
		return "", errors.New("approved seller account required")
	}
	url, secret := os.Getenv("SELLERS_URL"), os.Getenv("AUTH_GATEWAY_SECRET")
	if url == "" || secret == "" {
		return "", errors.New("seller service is not configured")
	}
	request, err := http.NewRequestWithContext(r.Context(), http.MethodGet, strings.TrimRight(url, "/")+"/internal/seller/resolve", nil)
	if err != nil {
		return "", errors.New("seller resolution unavailable")
	}
	request.Header.Set("X-Gateway-Auth", secret)
	request.Header.Set("X-User-ID", ownerID)
	response, err := (&http.Client{Timeout: 2 * time.Second}).Do(request)
	if err != nil {
		return "", errors.New("seller resolution unavailable")
	}
	defer response.Body.Close()
	var seller struct {
		ID string `json:"sellerId"`
	}
	if response.StatusCode != http.StatusOK || json.NewDecoder(response.Body).Decode(&seller) != nil || seller.ID == "" {
		return "", fmt.Errorf("approved seller account required")
	}
	return seller.ID, nil
}
