package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"math"
	"net/http"
	"os"
	"strings"
	"time"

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
	"github.com/shopclass/commerce/platform/s3"
	"github.com/shopclass/commerce/platform/staff"
)

//go:embed migrations/*.sql
var migrations embed.FS

type reviewRequest struct {
	ProductID string `json:"productId"`
	Rating    int    `json:"rating"`
	Body      string `json:"body"`
	// Photos are URLs returned by POST /v1/reviews/media, in display order.
	Photos []string `json:"photos"`
}

type moderationRequest struct {
	Status string `json:"status"`
}

type review struct {
	ID        string     `json:"id"`
	ProductID string     `json:"productId"`
	Rating    int        `json:"rating"`
	Body      string     `json:"body"`
	Status    string     `json:"status"`
	Photos    []string   `json:"photos,omitempty"`
	CreatedAt *time.Time `json:"createdAt,omitempty"`
}

type customerReview struct {
	ProductID string `json:"productId"`
	OrderID   string `json:"orderId"`
	ReviewID  string `json:"reviewId,omitempty"`
	Rating    int    `json:"rating,omitempty"`
	Body      string `json:"body,omitempty"`
	Status    string `json:"status"`
}

type service struct {
	db    *pgxpool.Pool
	media mediaStore // nil when S3_ENDPOINT is not set: photo uploads are refused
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
	s := &service{db: db}
	if os.Getenv("S3_ENDPOINT") != "" {
		store, err := s3.FromEnv()
		if err != nil {
			log.Fatal(err)
		}
		s.media = store
		go ensurePhotoBucket(ctx, store)
		go s.deleteUnattachedPhotosDaily(ctx)
	}
	brokers := strings.Split(required("KAFKA_BOOTSTRAP_SERVERS"), ",")
	go relay(ctx, db, brokers)
	go consumeOrders(ctx, s, brokers)
	go consumeDeliveries(ctx, s, brokers)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) { httpx.JSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /readyz", s.health)
	mux.HandleFunc("GET /v1/reviews/product/{productId}", s.list)
	mux.HandleFunc("GET /v1/reviews/summary", s.summary)
	mux.HandleFunc("GET /v1/reviews/mine", s.listMine)
	mux.HandleFunc("POST /v1/reviews", s.submit)
	mux.HandleFunc("POST /v1/reviews/media", s.uploadPhoto)
	mux.HandleFunc("GET /v1/reviews/media/{name}", s.servePhoto)
	mux.HandleFunc("GET /v1/admin/reviews", s.pending)
	mux.HandleFunc("PATCH /v1/admin/reviews/{id}", s.moderate)
	if err := httpx.Serve(ctx, httpx.NewServer(":8096", httpx.Correlation(principal.Protect(httpx.WithPoolAndOutboxMetrics(mux, os.Getenv("METRICS_TOKEN"), db))))); err != nil {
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
	log.Fatal("reviews database is unavailable")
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
	rows, err := s.db.Query(r.Context(),
		`SELECT id,product_id,rating,body,status FROM reviews
		 WHERE product_id=$1 AND status='APPROVED' ORDER BY created_at DESC LIMIT 50`,
		r.PathValue("productId"))
	if err != nil {
		httpx.Error(w, 500, "could not read reviews")
		return
	}
	defer rows.Close()
	results := []review{}
	for rows.Next() {
		var result review
		if rows.Scan(&result.ID, &result.ProductID, &result.Rating, &result.Body, &result.Status) != nil {
			httpx.Error(w, 500, "could not decode review")
			return
		}
		results = append(results, result)
	}
	rows.Close()
	if err := withPhotos(r.Context(), s, results); err != nil {
		httpx.Error(w, 500, "could not read review photos")
		return
	}
	httpx.JSON(w, 200, map[string]any{"items": results, "count": len(results)})
}

// withPhotos fills in each review's photos.
func withPhotos(ctx context.Context, s *service, reviews []review) error {
	reviewIDs := make([]string, len(reviews))
	for i := range reviews {
		reviewIDs[i] = reviews[i].ID
	}
	photos, err := photosOf(ctx, s.db, reviewIDs)
	if err != nil {
		return err
	}
	for i := range reviews {
		reviews[i].Photos = photos[reviews[i].ID]
	}
	return nil
}

// pending lists reviews waiting for moderation, oldest first, with their
// photos, so an administrator sees exactly what approving would publish.
func (s *service) pending(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.ReviewsModerate) {
		return
	}
	rows, err := s.db.Query(r.Context(), `SELECT id,product_id,rating,body,status,created_at FROM reviews
		WHERE status='PENDING' ORDER BY created_at, id LIMIT 100`)
	if err != nil {
		httpx.Error(w, 503, "could not read reviews")
		return
	}
	defer rows.Close()
	results := []review{}
	for rows.Next() {
		var result review
		var created time.Time
		if rows.Scan(&result.ID, &result.ProductID, &result.Rating, &result.Body, &result.Status, &created) != nil {
			httpx.Error(w, 503, "could not decode review")
			return
		}
		result.CreatedAt = &created
		results = append(results, result)
	}
	rows.Close()
	if err := withPhotos(r.Context(), s, results); err != nil {
		httpx.Error(w, 503, "could not read review photos")
		return
	}
	httpx.JSON(w, 200, map[string]any{"items": results, "count": len(results)})
}

type ratingSummary struct {
	ProductID string  `json:"productId"`
	Average   float64 `json:"average"`
	Count     int64   `json:"count"`
}

const maxSummaryProducts = 100

// summaryProductIDs parses ?productIds=a,b,c (or repeated productIds params),
// dropping blanks and duplicates. It rejects oversized requests.
func summaryProductIDs(values []string) ([]string, error) {
	seen := map[string]bool{}
	ids := []string{}
	for _, value := range values {
		for _, id := range strings.Split(value, ",") {
			id = strings.TrimSpace(id)
			if id == "" || seen[id] {
				continue
			}
			if len(id) > 160 {
				return nil, fmt.Errorf("product IDs cannot exceed 160 characters")
			}
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) > maxSummaryProducts {
		return nil, fmt.Errorf("at most %d product IDs per request", maxSummaryProducts)
	}
	return ids, nil
}

// summary returns the average rating and number of approved reviews for each
// requested product in one query, so listing pages can show stars on every
// card. Products without approved reviews are omitted.
func (s *service) summary(w http.ResponseWriter, r *http.Request) {
	ids, err := summaryProductIDs(r.URL.Query()["productIds"])
	if err != nil {
		httpx.Error(w, 400, err.Error())
		return
	}
	results := []ratingSummary{}
	if len(ids) > 0 {
		rows, err := s.db.Query(r.Context(),
			`SELECT product_id, AVG(rating)::float8, COUNT(*) FROM reviews
			 WHERE status='APPROVED' AND product_id = ANY($1)
			 GROUP BY product_id ORDER BY product_id`, ids)
		if err != nil {
			httpx.Error(w, 503, "could not read review summaries")
			return
		}
		defer rows.Close()
		for rows.Next() {
			var result ratingSummary
			if err := rows.Scan(&result.ProductID, &result.Average, &result.Count); err != nil {
				httpx.Error(w, 500, "could not decode review summary")
				return
			}
			result.Average = math.Round(result.Average*10) / 10
			results = append(results, result)
		}
		if err := rows.Err(); err != nil {
			httpx.Error(w, 503, "could not read review summaries")
			return
		}
	}
	httpx.JSON(w, 200, map[string]any{"items": results})
}

func (s *service) listMine(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, http.StatusUnauthorized, "authenticated customer is required")
		return
	}
	rows, err := s.db.Query(r.Context(), `
		SELECT p.product_id,p.order_id,COALESCE(v.id,''),COALESCE(v.rating,0),
			COALESCE(v.body,''),COALESCE(v.status,'NOT_REVIEWED')
		FROM verified_purchases p
		LEFT JOIN reviews v ON v.customer_id=p.customer_id AND v.product_id=p.product_id
		WHERE p.customer_id=$1
		ORDER BY p.created_at DESC,p.product_id
		LIMIT 100`, customerID)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read your reviews")
		return
	}
	defer rows.Close()
	results := make([]customerReview, 0)
	for rows.Next() {
		var result customerReview
		if err := rows.Scan(&result.ProductID, &result.OrderID, &result.ReviewID, &result.Rating, &result.Body, &result.Status); err != nil {
			httpx.Error(w, http.StatusServiceUnavailable, "could not decode your reviews")
			return
		}
		results = append(results, result)
	}
	if err := rows.Err(); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read your reviews")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": results})
}

func (s *service) submit(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, 401, "authenticated customer is required")
		return
	}
	var req reviewRequest
	if json.NewDecoder(r.Body).Decode(&req) != nil || !validReviewRequest(req) {
		httpx.Error(w, 400, "valid product, rating and review body are required")
		return
	}
	if !validPhotoList(req.Photos) {
		httpx.Error(w, 400, "photos must be up to 4 different photos uploaded for this review")
		return
	}
	req.ProductID = strings.TrimSpace(req.ProductID)
	req.Body = strings.TrimSpace(req.Body)
	var purchased bool
	if s.db.QueryRow(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM verified_purchases WHERE customer_id=$1 AND product_id=$2)`,
		customerID, req.ProductID).Scan(&purchased) != nil {
		httpx.Error(w, 503, "could not verify purchase")
		return
	}
	if !purchased {
		httpx.Error(w, 403, "only customers who purchased this product may review it")
		return
	}

	id := ids.New()
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	if _, err = tx.Exec(r.Context(),
		`INSERT INTO reviews(id,product_id,customer_id,rating,body,status) VALUES($1,$2,$3,$4,$5,'PENDING')`,
		id, req.ProductID, customerID, req.Rating, req.Body); err != nil {
		httpx.Error(w, 409, "a review already exists for this product")
		return
	}
	if err = attachPhotos(r.Context(), tx, id, customerID, req.ProductID, req.Photos); err != nil {
		if errors.Is(err, errInvalidPhoto) {
			httpx.Error(w, 400, "a photo was not uploaded by you for this product, or is already used")
		} else {
			httpx.Error(w, 500, "could not attach review photos")
		}
		return
	}
	event := contracts.NewEvent(r.Context(), contracts.ReviewSubmitted, "reviews", "review", id,
		httpx.CorrelationID(r), "", contracts.ReviewData{
			ReviewID: id, ProductID: req.ProductID, CustomerID: customerID,
			Rating: req.Rating, Status: "PENDING",
		}, time.Now().UTC())
	payload, _ := json.Marshal(event)
	if _, err = tx.Exec(r.Context(),
		`INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)`,
		event.ID, "commerce.reviews.v1", event.Key, payload, event.OccurredAt); err != nil {
		httpx.Error(w, 500, "could not queue review")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "could not commit review")
		return
	}
	httpx.JSON(w, 201, review{ID: id, ProductID: req.ProductID, Rating: req.Rating, Body: req.Body, Status: "PENDING", Photos: req.Photos})
}

func validReviewRequest(req reviewRequest) bool {
	productID := strings.TrimSpace(req.ProductID)
	body := strings.TrimSpace(req.Body)
	return productID != "" && len(productID) <= 160 && req.Rating >= 1 && req.Rating <= 5 && len(body) >= 2 && len(body) <= 2000
}

func (s *service) moderate(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.ReviewsModerate) {
		return
	}
	var req moderationRequest
	if json.NewDecoder(r.Body).Decode(&req) != nil || (req.Status != "APPROVED" && req.Status != "REJECTED") {
		httpx.Error(w, 400, "status must be APPROVED or REJECTED")
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	var result review
	if tx.QueryRow(r.Context(),
		`UPDATE reviews SET status=$2,updated_at=now() WHERE id=$1
		 RETURNING id,product_id,rating,body,status`, r.PathValue("id"), req.Status).Scan(
		&result.ID, &result.ProductID, &result.Rating, &result.Body, &result.Status) != nil {
		httpx.Error(w, 404, "review not found")
		return
	}
	event := contracts.NewEvent(r.Context(), contracts.ReviewModerated, "reviews", "review", result.ID,
		httpx.CorrelationID(r), "", contracts.ReviewData{
			ReviewID: result.ID, ProductID: result.ProductID, CustomerID: "",
			Rating: result.Rating, Status: result.Status,
		}, time.Now().UTC())
	payload, _ := json.Marshal(event)
	if _, err = tx.Exec(r.Context(),
		`INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)`,
		event.ID, "commerce.reviews.v1", event.Key, payload, event.OccurredAt); err != nil {
		httpx.Error(w, 500, "could not queue moderation")
		return
	}
	if err = audit.Record(r.Context(), tx, r, "reviews", "review.moderate", "review", result.ID, result.Status); err != nil {
		httpx.Error(w, 503, "could not record the activity log")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "could not commit moderation")
		return
	}
	httpx.JSON(w, 200, result)
}

func consumeOrders(ctx context.Context, s *service, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.orders.v1", "reviews-orders-v1",
		func(ctx context.Context, raw []byte) error {
			var event contracts.Event[contracts.OrderPlacedData]
			if json.Unmarshal(raw, &event) != nil || event.Type != contracts.OrderPlaced {
				return nil
			}
			productIDs := make([]string, 0, len(event.Data.Lines))
			for _, line := range event.Data.Lines {
				productIDs = append(productIDs, line.ProductID)
			}
			if len(productIDs) == 0 && event.Data.ProductID != "" {
				productIDs = append(productIDs, event.Data.ProductID)
			}
			return s.recordOrderPlaced(ctx, event.ID, event.Data.OrderID, event.Data.CustomerID, productIDs)
		})
	if err != nil {
		slog.Error("order consumer stopped", "error", err)
	}
}

func consumeDeliveries(ctx context.Context, s *service, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.fulfilment.v1", "reviews-fulfilment-v1",
		func(ctx context.Context, raw []byte) error {
			var event contracts.Event[contracts.OrderDeliveredData]
			if json.Unmarshal(raw, &event) != nil || event.Type != contracts.OrderDelivered {
				return nil
			}
			return s.recordOrderDelivered(ctx, event.ID, event.Data.OrderID, event.Data.CustomerID)
		})
	if err != nil {
		slog.Error("delivery consumer stopped", "error", err)
	}
}

// promoteDelivered makes the order's products reviewable once the order is
// both known (OrderPlaced) and delivered (OrderDelivered), whichever came last.
func promoteDelivered(ctx context.Context, tx pgx.Tx, orderID string) error {
	_, err := tx.Exec(ctx, `INSERT INTO verified_purchases(customer_id,product_id,order_id)
		SELECT p.customer_id,p.product_id,p.order_id FROM order_purchases p
		JOIN delivered_orders d ON d.order_id=p.order_id
		WHERE p.order_id=$1
		ON CONFLICT(customer_id,product_id) DO NOTHING`, orderID)
	return err
}

func (s *service) recordOrderPlaced(ctx context.Context, eventID, orderID, customerID string, productIDs []string) error {
	if orderID == "" || customerID == "" {
		return eventbus.Permanent(errors.New("order placed event is missing order or customer ID"))
	}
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
	for _, productID := range productIDs {
		if productID == "" {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO order_purchases(order_id,product_id,customer_id) VALUES($1,$2,$3)
			ON CONFLICT(order_id,product_id) DO NOTHING`, orderID, productID, customerID); err != nil {
			return err
		}
	}
	if err := promoteDelivered(ctx, tx, orderID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *service) recordOrderDelivered(ctx context.Context, eventID, orderID, customerID string) error {
	if orderID == "" || customerID == "" {
		return eventbus.Permanent(errors.New("order delivered event is missing order or customer ID"))
	}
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
	if _, err := tx.Exec(ctx, `INSERT INTO delivered_orders(order_id,customer_id) VALUES($1,$2)
		ON CONFLICT(order_id) DO NOTHING`, orderID, customerID); err != nil {
		return err
	}
	if err := promoteDelivered(ctx, tx, orderID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func relay(ctx context.Context, db *pgxpool.Pool, brokers []string) {
	eventbus.RunOutboxRelay(ctx, db, brokers)
}
