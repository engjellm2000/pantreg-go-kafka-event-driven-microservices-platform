package main

import (
	"context"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/audit"
	"github.com/shopclass/commerce/platform/dbx"
	"github.com/shopclass/commerce/platform/eventbus"
	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/iban"
	"github.com/shopclass/commerce/platform/ids"
	"github.com/shopclass/commerce/platform/migrate"
	"github.com/shopclass/commerce/platform/principal"
	"github.com/shopclass/commerce/platform/sellerauth"
	"github.com/shopclass/commerce/platform/staff"
)

//go:embed migrations/*.sql
var migrations embed.FS

// sellerShipment is one seller's part of an order. Multi-seller orders have
// one shipment per seller; each is dispatched and tracked independently.
type sellerShipment struct {
	ID             string                    `json:"id"`
	OrderID        string                    `json:"orderId"`
	SellerID       string                    `json:"sellerId"`
	SellerName     string                    `json:"sellerName,omitempty"`
	Status         string                    `json:"status"`
	Courier        string                    `json:"courier"`
	TrackingNumber string                    `json:"trackingNumber,omitempty"`
	Lines          []contracts.OrderLineData `json:"lines"`
	UpdatedAt      string                    `json:"updatedAt,omitempty"`
}

// shipment is the customer-facing summary of an order's fulfilment. The
// top-level fields describe the least advanced active shipment so existing
// clients keep working; Shipments lists every seller shipment.
type shipment struct {
	ID             string `json:"id"`
	OrderID        string `json:"orderId"`
	CustomerID     string `json:"customerId,omitempty"`
	Status         string `json:"status"`
	Courier        string `json:"courier"`
	TrackingNumber string `json:"trackingNumber,omitempty"`
	City           string `json:"city,omitempty"`
	UpdatedAt      string `json:"updatedAt,omitempty"`
	// ReturnBy is when the return window closes: returnWindow after the
	// order's last delivered shipment. Empty until something is delivered.
	ReturnBy  string           `json:"returnBy,omitempty"`
	Shipments []sellerShipment `json:"shipments"`
}

// returnWindow is how long after the order's last delivery a return can be
// requested (the delivered email promises 14 days).
const returnWindow = 14 * 24 * time.Hour

// sellerShipmentView is what a seller sees: enough to pack and deliver.
type sellerShipmentView struct {
	sellerShipment
	RecipientName  string    `json:"recipientName"`
	RecipientPhone string    `json:"recipientPhone"`
	Address        string    `json:"address"`
	City           string    `json:"city"`
	PostalCode     string    `json:"postalCode,omitempty"`
	Note           string    `json:"note,omitempty"`
	CreatedAt      time.Time `json:"createdAt"`
}

type statusRequest struct {
	Status         string `json:"status"`
	Courier        string `json:"courier"`
	TrackingNumber string `json:"trackingNumber"`
}

type returnRequest struct {
	ID           string     `json:"id"`
	OrderID      string     `json:"orderId"`
	CustomerID   string     `json:"customerId,omitempty"`
	Reason       string     `json:"reason"`
	Details      string     `json:"details,omitempty"`
	Status       string     `json:"status"`
	DecisionNote string     `json:"decisionNote,omitempty"`
	DecidedBy    string     `json:"decidedBy,omitempty"`
	DecidedAt    *time.Time `json:"decidedAt,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
	// RefundIBANLast4 identifies the account a cash order is refunded to.
	RefundIBANLast4 string `json:"refundIbanLast4,omitempty"`
	// RefundIBAN and RefundAccountHolder are filled only for staff who pay
	// refunds (withRefundAccount); the stored values stay unexported.
	RefundIBAN          string `json:"refundIban,omitempty"`
	RefundAccountHolder string `json:"refundAccountHolder,omitempty"`
	refundIBAN          string
	refundHolder        string
}

// withRefundAccount reveals the full refund account to staff who pay refunds.
func (q returnRequest) withRefundAccount() returnRequest {
	q.RefundIBAN, q.RefundAccountHolder = q.refundIBAN, q.refundHolder
	return q
}

type returnCreateRequest struct {
	OrderID string `json:"orderId"`
	Reason  string `json:"reason"`
	Details string `json:"details"`
	// A cash-on-delivery order is refunded by bank transfer to this account.
	RefundIBAN          string `json:"refundIban"`
	RefundAccountHolder string `json:"refundAccountHolder"`
}

type returnDecisionRequest struct {
	Status string `json:"status"`
	Note   string `json:"note"`
}

type returnReceiveRequest struct {
	Restock bool   `json:"restock"`
	Note    string `json:"note"`
}

type service struct{ db *pgxpool.Pool }

// statusRank orders shipment states for the customer summary.
var statusRank = map[string]int{"AWAITING_PAYMENT": 0, "READY": 1, "DISPATCHED": 2, "IN_TRANSIT": 3, "DELIVERED": 4, "CANCELLED": 5}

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
	go consumeOrders(ctx, s, brokers)
	go s.clearRefundAccountsLoop(ctx)

	m := http.NewServeMux()
	m.HandleFunc("GET /healthz", s.health)
	m.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) { httpx.JSON(w, 200, map[string]string{"status": "ok"}) })
	m.HandleFunc("GET /readyz", s.health)
	m.HandleFunc("GET /v1/fulfilments", s.list)
	m.HandleFunc("GET /v1/fulfilments/{orderId}", s.get)
	m.HandleFunc("PATCH /v1/fulfilments/{orderId}/status", s.updateOrderStatus)
	m.HandleFunc("GET /v1/seller/shipments", s.sellerShipments)
	m.HandleFunc("PATCH /v1/seller/shipments/{id}/status", s.sellerUpdateShipment)
	m.HandleFunc("GET /v1/admin/shipments", s.adminShipments)
	m.HandleFunc("PATCH /v1/admin/shipments/{id}/status", s.adminUpdateShipment)
	m.HandleFunc("GET /v1/returns", s.listReturns)
	m.HandleFunc("POST /v1/returns", s.createReturn)
	m.HandleFunc("GET /v1/return-links", s.linkedReturn)
	m.HandleFunc("POST /v1/return-links", s.createLinkedReturn)
	m.HandleFunc("GET /v1/admin/returns", s.listAdminReturns)
	m.HandleFunc("PATCH /v1/admin/returns/{id}", s.reviewReturn)
	m.HandleFunc("POST /v1/admin/returns/{id}/receive", s.receiveReturn)
	if err := httpx.Serve(ctx, httpx.NewServer(":8094", httpx.Correlation(principal.Protect(httpx.WithPoolAndOutboxMetrics(m, os.Getenv("METRICS_TOKEN"), db))))); err != nil {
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
	log.Fatal("fulfilment database is unavailable")
	return nil
}

func (s *service) health(w http.ResponseWriter, r *http.Request) {
	if dbx.Ping(r.Context(), s.db) != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	httpx.JSON(w, 200, map[string]string{"status": "ok"})
}

const shipmentColumns = `id,order_id,customer_id,seller_id,seller_name,status,courier,COALESCE(tracking_number,''),city,lines,updated_at,delivered_at`

type shipmentRow struct {
	sellerShipment
	customerID string
	city       string
	updated    time.Time
	delivered  *time.Time
}

func scanShipments(rows pgx.Rows) ([]shipmentRow, error) {
	defer rows.Close()
	out := []shipmentRow{}
	for rows.Next() {
		var row shipmentRow
		var lines []byte
		if err := rows.Scan(&row.ID, &row.OrderID, &row.customerID, &row.SellerID, &row.SellerName, &row.Status,
			&row.Courier, &row.TrackingNumber, &row.city, &lines, &row.updated, &row.delivered); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(lines, &row.Lines); err != nil {
			return nil, err
		}
		if row.Lines == nil {
			row.Lines = []contracts.OrderLineData{}
		}
		row.UpdatedAt = row.updated.UTC().Format(time.RFC3339)
		out = append(out, row)
	}
	return out, rows.Err()
}

// summarize builds one customer-facing record per order.
func summarize(rows []shipmentRow) []shipment {
	byOrder := map[string]*shipment{}
	lastDelivered := map[string]time.Time{}
	order := []string{}
	for _, row := range rows {
		if row.delivered != nil && row.delivered.After(lastDelivered[row.OrderID]) {
			lastDelivered[row.OrderID] = *row.delivered
		}
		summary, ok := byOrder[row.OrderID]
		if !ok {
			summary = &shipment{OrderID: row.OrderID, CustomerID: row.customerID, Status: "", Shipments: []sellerShipment{}}
			byOrder[row.OrderID] = summary
			order = append(order, row.OrderID)
		}
		summary.Shipments = append(summary.Shipments, row.sellerShipment)
		lead := summary.Status == "" ||
			(row.Status != "CANCELLED" && (summary.Status == "CANCELLED" || statusRank[row.Status] < statusRank[summary.Status]))
		if lead {
			summary.ID, summary.Status, summary.Courier = row.ID, row.Status, row.Courier
			summary.TrackingNumber, summary.City, summary.UpdatedAt = row.TrackingNumber, row.city, row.UpdatedAt
		}
	}
	out := make([]shipment, 0, len(order))
	for _, id := range order {
		if delivered, ok := lastDelivered[id]; ok {
			byOrder[id].ReturnBy = delivered.Add(returnWindow).UTC().Format(time.RFC3339)
		}
		out = append(out, *byOrder[id])
	}
	return out
}

func (s *service) get(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, 401, "authenticated customer is required")
		return
	}
	rows, err := s.db.Query(r.Context(), `SELECT `+shipmentColumns+` FROM shipments WHERE order_id=$1 AND customer_id=$2 ORDER BY seller_id`,
		r.PathValue("orderId"), customerID)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	shipments, err := scanShipments(rows)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	if len(shipments) == 0 {
		httpx.Error(w, http.StatusNotFound, "fulfilment not found")
		return
	}
	httpx.JSON(w, 200, summarize(shipments)[0])
}

func fulfilmentLookupError(err error) (int, string) {
	if errors.Is(err, pgx.ErrNoRows) {
		return http.StatusNotFound, "fulfilment not found"
	}
	return http.StatusServiceUnavailable, "database unavailable"
}

func (s *service) list(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, http.StatusUnauthorized, "authenticated customer is required")
		return
	}
	orderIDs, err := parseOrderIDs(r.URL.Query()["orderId"])
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "at most 50 valid order IDs are allowed")
		return
	}
	if len(orderIDs) == 0 {
		httpx.JSON(w, http.StatusOK, []shipment{})
		return
	}
	rows, err := s.db.Query(r.Context(), `SELECT `+shipmentColumns+` FROM shipments
		WHERE customer_id=$1 AND order_id=ANY($2::text[]) ORDER BY updated_at DESC`, customerID, orderIDs)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	shipments, err := scanShipments(rows)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	httpx.JSON(w, http.StatusOK, summarize(shipments))
}

func parseOrderIDs(values []string) ([]string, error) {
	if len(values) > 50 {
		return nil, errors.New("too many order IDs")
	}
	seen := make(map[string]struct{}, len(values))
	orderIDs := make([]string, 0, len(values))
	for _, value := range values {
		orderID := strings.TrimSpace(value)
		if orderID == "" || len(orderID) > 128 {
			return nil, errors.New("invalid order ID")
		}
		if _, exists := seen[orderID]; exists {
			continue
		}
		seen[orderID] = struct{}{}
		orderIDs = append(orderIDs, orderID)
	}
	return orderIDs, nil
}

// sellerShipments lists the caller's own shipments, newest first.
func (s *service) sellerShipments(w http.ResponseWriter, r *http.Request) {
	seller, ok := resolveSeller(w, r)
	if !ok {
		return
	}
	status := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("status")))
	if status != "" && !validStatus(status) && status != "AWAITING_PAYMENT" {
		httpx.Error(w, 400, "invalid status filter")
		return
	}
	rows, err := s.db.Query(r.Context(), `SELECT id,order_id,seller_id,seller_name,status,courier,COALESCE(tracking_number,''),
		lines,updated_at,recipient_name,recipient_phone,address,city,postal_code,note,created_at
		FROM shipments WHERE seller_id=$1 AND ($2='' OR status=$2) ORDER BY created_at DESC LIMIT 200`, seller.ID, status)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	defer rows.Close()
	out := []sellerShipmentView{}
	for rows.Next() {
		var view sellerShipmentView
		var lines []byte
		var updated time.Time
		if err := rows.Scan(&view.ID, &view.OrderID, &view.SellerID, &view.SellerName, &view.Status, &view.Courier,
			&view.TrackingNumber, &lines, &updated, &view.RecipientName, &view.RecipientPhone, &view.Address,
			&view.City, &view.PostalCode, &view.Note, &view.CreatedAt); err != nil {
			httpx.Error(w, http.StatusServiceUnavailable, "could not read shipments")
			return
		}
		_ = json.Unmarshal(lines, &view.Lines)
		view.UpdatedAt = updated.UTC().Format(time.RFC3339)
		out = append(out, view)
	}
	if err := rows.Err(); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read shipments")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": out})
}

func resolveSeller(w http.ResponseWriter, r *http.Request) (sellerauth.Seller, bool) {
	seller, err := sellerauth.Resolve(r.Context(), r.Header.Get("X-Customer-ID"))
	if errors.Is(err, sellerauth.ErrNotSeller) {
		httpx.Error(w, http.StatusForbidden, "approved seller account required")
		return seller, false
	}
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "seller resolution unavailable")
		return seller, false
	}
	return seller, true
}

func (s *service) sellerUpdateShipment(w http.ResponseWriter, r *http.Request) {
	seller, ok := resolveSeller(w, r)
	if !ok {
		return
	}
	s.updateShipment(w, r, r.PathValue("id"), seller.ID)
}

func (s *service) adminUpdateShipment(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.ShipmentsMove) {
		return
	}
	s.updateShipment(w, r, r.PathValue("id"), "")
}

// recordShipmentMove logs a staff member's shipment move in the activity log.
func recordShipmentMove(r *http.Request, tx pgx.Tx, shipmentID, from, to string) error {
	if from == to {
		return nil
	}
	return audit.Record(r.Context(), tx, r, "fulfilment", "shipment.move", "shipment", shipmentID, from+"→"+to)
}

func decodeStatus(w http.ResponseWriter, r *http.Request) (statusRequest, bool) {
	var req statusRequest
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil {
		httpx.Error(w, 400, "valid status is required")
		return req, false
	}
	req.Status = strings.ToUpper(strings.TrimSpace(req.Status))
	req.Courier = strings.TrimSpace(req.Courier)
	req.TrackingNumber = strings.TrimSpace(req.TrackingNumber)
	if !validStatus(req.Status) || len(req.Courier) > 80 || len(req.TrackingNumber) > 80 {
		httpx.Error(w, 400, "invalid fulfilment status, courier or tracking number")
		return req, false
	}
	return req, true
}

// updateShipment moves one shipment. sellerID, when set, restricts the update
// to that seller's shipment.
func (s *service) updateShipment(w http.ResponseWriter, r *http.Request, shipmentID, sellerID string) {
	req, ok := decodeStatus(w, r)
	if !ok {
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	rows, err := tx.Query(r.Context(), `SELECT `+shipmentColumns+` FROM shipments
		WHERE id=$1 AND ($2='' OR seller_id=$2) FOR UPDATE`, shipmentID, sellerID)
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	found, err := scanShipments(rows)
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	if len(found) == 0 {
		httpx.Error(w, 404, "shipment not found")
		return
	}
	updated, status, message := s.transition(r.Context(), tx, found[0], req, httpx.CorrelationID(r))
	if message != "" {
		httpx.Error(w, status, message)
		return
	}
	if sellerID == "" {
		if err := recordShipmentMove(r, tx, shipmentID, found[0].Status, updated.Status); err != nil {
			httpx.Error(w, 503, "could not record the activity log")
			return
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 503, "could not commit fulfilment update")
		return
	}
	httpx.JSON(w, 200, updated)
}

// updateOrderStatus is the operator shortcut that moves every active shipment
// of an order (single-seller orders have exactly one).
func (s *service) updateOrderStatus(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.ShipmentsMove) {
		return
	}
	req, ok := decodeStatus(w, r)
	if !ok {
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	rows, err := tx.Query(r.Context(), `SELECT `+shipmentColumns+` FROM shipments
		WHERE order_id=$1 AND status<>'CANCELLED' ORDER BY seller_id FOR UPDATE`, r.PathValue("orderId"))
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	found, err := scanShipments(rows)
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	if len(found) == 0 {
		httpx.Error(w, 404, "fulfilment not found")
		return
	}
	updatedRows := make([]shipmentRow, 0, len(found))
	for _, row := range found {
		updated, status, message := s.transition(r.Context(), tx, row, req, httpx.CorrelationID(r))
		if message != "" {
			httpx.Error(w, status, message)
			return
		}
		if err := recordShipmentMove(r, tx, row.ID, row.Status, updated.Status); err != nil {
			httpx.Error(w, 503, "could not record the activity log")
			return
		}
		row.sellerShipment = updated
		updatedRows = append(updatedRows, row)
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 503, "could not commit fulfilment update")
		return
	}
	httpx.JSON(w, 200, summarize(updatedRows)[0])
}

// transition applies one validated status change, emits FulfilmentUpdated,
// and emits OrderDelivered once every active shipment of the order is
// delivered.
func (s *service) transition(ctx context.Context, tx pgx.Tx, row shipmentRow, req statusRequest, correlationID string) (sellerShipment, int, string) {
	if row.Status == req.Status {
		return row.sellerShipment, 0, ""
	}
	if !validFulfilmentTransition(row.Status, req.Status) {
		return row.sellerShipment, http.StatusConflict, "invalid fulfilment status transition"
	}
	courier, tracking := row.Courier, row.TrackingNumber
	if req.Courier != "" {
		courier = req.Courier
	}
	if req.TrackingNumber != "" {
		tracking = req.TrackingNumber
	}
	var updated time.Time
	if err := tx.QueryRow(ctx, `UPDATE shipments SET status=$2,courier=$3,tracking_number=$4,updated_at=now(),
		delivered_at=CASE WHEN $2='DELIVERED' THEN now() ELSE delivered_at END
		WHERE id=$1 RETURNING updated_at`, row.ID, req.Status, courier, tracking).Scan(&updated); err != nil {
		return row.sellerShipment, http.StatusServiceUnavailable, "could not update fulfilment status"
	}
	row.Status, row.Courier, row.TrackingNumber = req.Status, courier, tracking
	row.UpdatedAt = updated.UTC().Format(time.RFC3339)
	event := contracts.NewEvent(ctx, contracts.FulfilmentUpdated, "fulfilment", "order", row.OrderID, correlationID, "",
		fulfilmentData(row), time.Now().UTC())
	if err := queue(ctx, tx, event.ID, event.Key, event, event.OccurredAt); err != nil {
		return row.sellerShipment, http.StatusServiceUnavailable, "could not queue fulfilment event"
	}
	if req.Status == "DELIVERED" {
		if err := emitDeliveredIfComplete(ctx, tx, row.OrderID, row.customerID, correlationID); err != nil {
			return row.sellerShipment, http.StatusServiceUnavailable, "could not record delivery"
		}
	}
	return row.sellerShipment, 0, ""
}

func emitDeliveredIfComplete(ctx context.Context, tx pgx.Tx, orderID, customerID, correlationID string) error {
	var pending int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM shipments WHERE order_id=$1 AND status NOT IN ('DELIVERED','CANCELLED')`,
		orderID).Scan(&pending); err != nil {
		return err
	}
	if pending > 0 {
		return nil
	}
	tag, err := tx.Exec(ctx, `INSERT INTO delivered_orders(order_id) VALUES($1) ON CONFLICT DO NOTHING`, orderID)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	event := contracts.NewEvent(ctx, contracts.OrderDelivered, "fulfilment", "order", orderID, correlationID, "",
		contracts.OrderDeliveredData{OrderID: orderID, CustomerID: customerID}, time.Now().UTC())
	return queue(ctx, tx, event.ID, event.Key, event, event.OccurredAt)
}

func fulfilmentData(row shipmentRow) contracts.FulfilmentData {
	return contracts.FulfilmentData{
		FulfilmentID: row.ID, OrderID: row.OrderID, CustomerID: row.customerID, Status: row.Status,
		Courier: row.Courier, TrackingNumber: row.TrackingNumber, City: row.city,
		SellerID: row.SellerID, Lines: row.Lines,
	}
}

func queue(ctx context.Context, tx pgx.Tx, id, key string, event any, occurredAt time.Time) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)`,
		id, "commerce.fulfilment.v1", key, payload, occurredAt)
	return err
}

func (s *service) createReturn(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, 401, "authenticated customer is required")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
	var request returnCreateRequest
	if json.NewDecoder(r.Body).Decode(&request) != nil {
		httpx.Error(w, 400, "valid order and return reason are required")
		return
	}
	request.OrderID = strings.TrimSpace(request.OrderID)
	result, status, message := s.requestReturn(r.Context(), customerID, httpx.CorrelationID(r), request)
	if status != 201 {
		httpx.Error(w, status, message)
		return
	}
	httpx.JSON(w, 201, result)
}

// returnWindowClosed is the error when the return window has passed; the
// storefront recognises it to explain the refusal.
const returnWindowClosed = "the return window has closed"

// requestReturn opens a return request for a delivered order of customerID.
// It answers the HTTP status and, on failure, the error message.
func (s *service) requestReturn(ctx context.Context, customerID, correlationID string, request returnCreateRequest) (returnRequest, int, string) {
	request.Reason = normalizedReturnReason(request.Reason)
	request.Details = strings.TrimSpace(request.Details)
	if request.OrderID == "" || request.Reason == "" || len(request.Details) > 1000 {
		return returnRequest{}, 400, "valid order and return reason are required"
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return returnRequest{}, 503, "database unavailable"
	}
	defer tx.Rollback(ctx)

	var owned, delivered int
	var lastDelivered *time.Time
	var cash bool
	if err := tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE status='DELIVERED'), max(delivered_at),
		COALESCE(bool_or(payment_method='COD'),false)
		FROM shipments WHERE order_id=$1 AND customer_id=$2`, request.OrderID, customerID).Scan(&owned, &delivered, &lastDelivered, &cash); err != nil {
		return returnRequest{}, 503, "database unavailable"
	}
	if owned == 0 {
		return returnRequest{}, 404, "delivered order not found"
	}
	if delivered == 0 {
		return returnRequest{}, 409, "returns are available only for delivered orders"
	}
	if lastDelivered != nil && !time.Now().Before(lastDelivered.Add(returnWindow)) {
		return returnRequest{}, 409, returnWindowClosed
	}
	refundIBAN, refundHolder, refundLast4 := "", "", ""
	if cash {
		refundIBAN, refundHolder = iban.Normalize(request.RefundIBAN), strings.TrimSpace(request.RefundAccountHolder)
		if !iban.Valid(refundIBAN) {
			return returnRequest{}, 400, "a valid refund IBAN is required for cash orders"
		}
		if holder := []rune(refundHolder); len(holder) < 2 || len(holder) > 140 {
			return returnRequest{}, 400, "the account holder name is required"
		}
		refundLast4 = iban.Last4(refundIBAN)
	}

	result, err := scanReturnRequest(tx.QueryRow(ctx,
		`INSERT INTO return_requests(id,order_id,customer_id,reason,details,status,refund_iban,refund_account_holder,refund_iban_last4)
		 VALUES($1,$2,$3,$4,$5,'REQUESTED',NULLIF($6,''),NULLIF($7,''),NULLIF($8,''))
		 ON CONFLICT (order_id) WHERE status IN ('REQUESTED','APPROVED') DO NOTHING
		 RETURNING `+returnColumns,
		ids.New(), request.OrderID, customerID, request.Reason, request.Details, refundIBAN, refundHolder, refundLast4))
	if errors.Is(err, pgx.ErrNoRows) {
		return returnRequest{}, 409, "this order already has an active return request"
	}
	if err != nil {
		return returnRequest{}, 503, "database unavailable"
	}
	// Notifications confirms the request to the customer.
	if err := queueReturnStatus(ctx, tx, contracts.ReturnRequested, result, correlationID); err != nil {
		return returnRequest{}, 503, "could not queue return event"
	}
	if err := tx.Commit(ctx); err != nil {
		return returnRequest{}, 503, "database unavailable"
	}
	return result, 201, ""
}

const returnColumns = `id,order_id,customer_id,reason,details,status,decision_note,COALESCE(decided_by,''),decided_at,created_at,updated_at,
	COALESCE(refund_iban,''),COALESCE(refund_account_holder,''),COALESCE(refund_iban_last4,'')`

func (s *service) listReturns(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, 401, "authenticated customer is required")
		return
	}
	cursorValue := r.URL.Query().Get("cursor")
	if cursorValue == "" {
		cursorValue = r.Header.Get("Cursor")
	}
	cursor, err := parseReturnCursor(cursorValue)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid pagination cursor")
		return
	}

	var rows pgx.Rows
	if cursor == nil {
		rows, err = s.db.Query(r.Context(),
			`SELECT `+returnColumns+` FROM return_requests WHERE customer_id=$1 ORDER BY created_at DESC,id DESC LIMIT 51`, customerID)
	} else {
		rows, err = s.db.Query(r.Context(),
			`SELECT `+returnColumns+` FROM return_requests WHERE customer_id=$1 AND (created_at,id) < ($2,$3)
			 ORDER BY created_at DESC,id DESC LIMIT 51`, customerID, cursor.CreatedAt, cursor.ID)
	}
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	defer rows.Close()
	results := make([]returnRequest, 0)
	for rows.Next() {
		result, err := scanReturnRequest(rows)
		if err != nil {
			httpx.Error(w, 500, "could not decode return request")
			return
		}
		results = append(results, result)
	}
	if err := rows.Err(); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	if len(results) > 50 {
		last := results[49]
		results = results[:50]
		w.Header().Set("X-Next-Cursor", encodeReturnCursor(last.CreatedAt, last.ID))
	}
	httpx.JSON(w, 200, results)
}

type returnCursor struct {
	CreatedAt time.Time
	ID        string
}

func encodeReturnCursor(createdAt time.Time, id string) string {
	payload := createdAt.UTC().Format(time.RFC3339Nano) + "\n" + id
	return base64.RawURLEncoding.EncodeToString([]byte(payload))
}

func parseReturnCursor(cursor string) (*returnCursor, error) {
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
	return &returnCursor{CreatedAt: createdAt, ID: parts[1]}, nil
}

// listAdminReturns lists return requests for staff, open ones first,
// optionally for one order or one status. The refund account is shown in
// full only to staff who pay refunds.
func (s *service) listAdminReturns(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.ReturnsRead) {
		return
	}
	status := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("status")))
	if status != "" && status != "REQUESTED" && status != "APPROVED" && status != "REJECTED" && status != "RECEIVED" {
		httpx.Error(w, 400, "unknown return status")
		return
	}
	revealAccount := staff.Allowed(r.Header.Get("X-Principal-Role"), staff.RefundsManage)
	rows, err := s.db.Query(r.Context(),
		`SELECT `+returnColumns+` FROM return_requests
		 WHERE ($1='' OR order_id=$1) AND ($2='' OR status=$2)
		 ORDER BY CASE status WHEN 'REQUESTED' THEN 0 WHEN 'APPROVED' THEN 1 ELSE 2 END,created_at DESC LIMIT 100`,
		strings.TrimSpace(r.URL.Query().Get("orderId")), status)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read return requests")
		return
	}
	defer rows.Close()
	results := make([]returnRequest, 0)
	for rows.Next() {
		result, err := scanReturnRequest(rows)
		if err != nil {
			httpx.Error(w, 500, "could not decode return request")
			return
		}
		if revealAccount {
			result = result.withRefundAccount()
		}
		results = append(results, result)
	}
	if err := rows.Err(); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read return requests")
		return
	}
	httpx.JSON(w, 200, results)
}

func (s *service) reviewReturn(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.ReturnsReview) {
		return
	}
	if r.Header.Get("X-Customer-ID") == "" {
		httpx.Error(w, 403, "a signed-in staff member is required")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8*1024)
	var request returnDecisionRequest
	if json.NewDecoder(r.Body).Decode(&request) != nil {
		httpx.Error(w, 400, "valid moderation decision is required")
		return
	}
	request.Status = strings.ToUpper(strings.TrimSpace(request.Status))
	request.Note = strings.TrimSpace(request.Note)
	if (request.Status != "APPROVED" && request.Status != "REJECTED") || len(request.Note) > 500 ||
		(request.Status == "REJECTED" && request.Note == "") {
		httpx.Error(w, 400, "valid decision and review note are required")
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	result, err := scanReturnRequest(tx.QueryRow(r.Context(),
		`UPDATE return_requests SET status=$2,decision_note=$3,decided_by=$4,decided_at=now(),updated_at=now()
		 WHERE id=$1 AND status='REQUESTED'
		 RETURNING `+returnColumns,
		r.PathValue("id"), request.Status, request.Note, r.Header.Get("X-Customer-ID")))
	if errors.Is(err, pgx.ErrNoRows) {
		s.returnConflict(w, r, "return request has already been reviewed")
		return
	}
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not review return request")
		return
	}
	// Notifications tells the customer the decision.
	if err := queueReturnStatus(r.Context(), tx, contracts.ReturnDecided, result, httpx.CorrelationID(r)); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not queue return event")
		return
	}
	action := "return.approve"
	if result.Status == "REJECTED" {
		action = "return.reject"
	}
	if err := audit.Record(r.Context(), tx, r, "fulfilment", action, "return", result.ID, request.Note); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not record the activity log")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not review return request")
		return
	}
	httpx.JSON(w, 200, result)
}

// queueReturnStatus publishes a return request's new status, keyed by order
// so it stays ordered with the order's other fulfilment events.
func queueReturnStatus(ctx context.Context, tx pgx.Tx, eventType string, result returnRequest, correlationID string) error {
	event := contracts.NewEvent(ctx, eventType, "fulfilment", "order", result.OrderID, correlationID, "",
		contracts.ReturnStatusData{ReturnID: result.ID, OrderID: result.OrderID, CustomerID: result.CustomerID,
			Status: result.Status, Reason: result.Reason, DecisionNote: result.DecisionNote}, time.Now().UTC())
	return queue(ctx, tx, event.ID, event.Key, event, event.OccurredAt)
}

func (s *service) returnConflict(w http.ResponseWriter, r *http.Request, message string) {
	var exists bool
	if queryErr := s.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM return_requests WHERE id=$1)`,
		r.PathValue("id")).Scan(&exists); queryErr != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not verify return request")
		return
	}
	if exists {
		httpx.Error(w, 409, message)
	} else {
		httpx.Error(w, 404, "return request not found")
	}
}

// receiveReturn records that approved returned goods arrived back. It emits
// ReturnReceived: Payments queues the refund and, when restock is set,
// Inventory puts the units back on hand.
func (s *service) receiveReturn(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.ReturnsReceive) {
		return
	}
	if r.Header.Get("X-Customer-ID") == "" {
		httpx.Error(w, 403, "a signed-in staff member is required")
		return
	}
	var request returnReceiveRequest
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&request) != nil || len(request.Note) > 500 {
		httpx.Error(w, 400, "restock flag and optional note are required")
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	result, err := scanReturnRequest(tx.QueryRow(r.Context(),
		`UPDATE return_requests SET status='RECEIVED',received_at=now(),restocked=$2,
		 decision_note=CASE WHEN $3='' THEN decision_note ELSE $3 END,updated_at=now()
		 WHERE id=$1 AND status='APPROVED' RETURNING `+returnColumns,
		r.PathValue("id"), request.Restock, strings.TrimSpace(request.Note)))
	if errors.Is(err, pgx.ErrNoRows) {
		s.returnConflict(w, r, "only approved returns can be received")
		return
	}
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not record received return")
		return
	}
	rows, err := tx.Query(r.Context(), `SELECT `+shipmentColumns+` FROM shipments WHERE order_id=$1 AND status='DELIVERED'`, result.OrderID)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	delivered, err := scanShipments(rows)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	lines := []contracts.OrderLineData{}
	for _, row := range delivered {
		lines = append(lines, row.Lines...)
	}
	event := contracts.NewEvent(r.Context(), contracts.ReturnReceived, "fulfilment", "order", result.OrderID, httpx.CorrelationID(r), "",
		contracts.ReturnReceivedData{ReturnID: result.ID, OrderID: result.OrderID, CustomerID: result.CustomerID,
			Restock: request.Restock, Lines: lines}, time.Now().UTC())
	if err := queue(r.Context(), tx, event.ID, event.Key, event, event.OccurredAt); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not queue return event")
		return
	}
	condition := "restocked"
	if !request.Restock {
		condition = "not restocked"
	}
	if err := audit.Record(r.Context(), tx, r, "fulfilment", "return.receive", "return", result.ID,
		strings.TrimSpace(condition+" "+strings.TrimSpace(request.Note))); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not record the activity log")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not record received return")
		return
	}
	httpx.JSON(w, 200, result)
}

type returnRequestScanner interface {
	Scan(dest ...any) error
}

func scanReturnRequest(row returnRequestScanner) (returnRequest, error) {
	var result returnRequest
	err := row.Scan(&result.ID, &result.OrderID, &result.CustomerID, &result.Reason, &result.Details,
		&result.Status, &result.DecisionNote, &result.DecidedBy, &result.DecidedAt, &result.CreatedAt, &result.UpdatedAt,
		&result.refundIBAN, &result.refundHolder, &result.RefundIBANLast4)
	return result, err
}

func normalizedReturnReason(reason string) string {
	switch strings.ToUpper(strings.TrimSpace(reason)) {
	case "DAMAGED", "WRONG_ITEM", "NOT_AS_DESCRIBED", "CHANGED_MIND", "OTHER":
		return strings.ToUpper(strings.TrimSpace(reason))
	default:
		return ""
	}
}

func validStatus(status string) bool {
	switch status {
	case "READY", "DISPATCHED", "IN_TRANSIT", "DELIVERED", "CANCELLED":
		return true
	default:
		return false
	}
}

func validFulfilmentTransition(current, next string) bool {
	switch current {
	case "READY":
		return next == "DISPATCHED"
	case "DISPATCHED":
		return next == "IN_TRANSIT" || next == "DELIVERED"
	case "IN_TRANSIT":
		return next == "DELIVERED"
	default:
		return false
	}
}

func consumeOrders(ctx context.Context, s *service, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.orders.v1", "fulfilment-orders-v1",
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
				return s.create(ctx, event)
			case contracts.OrderCancelled, contracts.OrderFailed, contracts.OrderPaymentCompensationRequired:
				var event contracts.Event[struct {
					OrderID string `json:"orderId"`
				}]
				if err := json.Unmarshal(raw, &event); err != nil {
					return err
				}
				return s.closeShipments(ctx, event.ID, event.CorrelationID, event.Data.OrderID)
			case contracts.OrderPaid:
				// Paid orders ship.
				var event contracts.Event[struct {
					OrderID string `json:"orderId"`
				}]
				if err := json.Unmarshal(raw, &event); err != nil {
					return err
				}
				return s.markReady(ctx, event.ID, event.CorrelationID, event.Data.OrderID)
			case contracts.OrderConfirmed:
				// Cash-on-delivery orders ship once confirmed and the courier
				// collects payment; the method decides how a return is refunded.
				var event contracts.Event[contracts.OrderConfirmedData]
				if err := json.Unmarshal(raw, &event); err != nil {
					return err
				}
				return s.markConfirmed(ctx, event.ID, event.CorrelationID, event.Data.OrderID, event.Data.PaymentMethod)
			default:
				return nil
			}
		})
	if err != nil {
		slog.Error("fulfilment orders consumer stopped", "error", err)
	}
}

// splitBySeller groups order lines into one shipment per seller.
func splitBySeller(lines []contracts.OrderLineData) []sellerShipment {
	bySeller := map[string]*sellerShipment{}
	for _, line := range lines {
		sellerID := line.MerchantID
		if sellerID == "" {
			sellerID = "shopclass"
		}
		group, ok := bySeller[sellerID]
		if !ok {
			name := line.MerchantName
			if name == "" && sellerID == "shopclass" {
				name = "Pantreg"
			}
			group = &sellerShipment{SellerID: sellerID, SellerName: name, Lines: []contracts.OrderLineData{}}
			bySeller[sellerID] = group
		}
		group.Lines = append(group.Lines, line)
	}
	out := make([]sellerShipment, 0, len(bySeller))
	for _, group := range bySeller {
		out = append(out, *group)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SellerID < out[j].SellerID })
	return out
}

func claim(ctx context.Context, tx pgx.Tx, eventID string) (bool, error) {
	tag, err := tx.Exec(ctx, `INSERT INTO processed_events(event_id) VALUES($1) ON CONFLICT DO NOTHING`, eventID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s *service) create(ctx context.Context, event contracts.Event[contracts.OrderPlacedData]) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if fresh, err := claim(ctx, tx, event.ID); err != nil || !fresh {
		if err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	data := event.Data
	lines := data.Lines
	if len(lines) == 0 {
		lines = []contracts.OrderLineData{{ProductID: data.ProductID, Quantity: data.Quantity}}
	}
	delivery := data.Delivery
	for _, group := range splitBySeller(lines) {
		id := ids.New()
		tracking := "SC-" + strings.ToUpper(id[len(id)-10:])
		rawLines, err := json.Marshal(group.Lines)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx,
			`INSERT INTO shipments(id,order_id,customer_id,seller_id,seller_name,status,courier,tracking_number,lines,
			  recipient_name,recipient_phone,address,city,postal_code,note)
			 VALUES($1,$2,$3,$4,$5,'AWAITING_PAYMENT','Pantreg',$6,$7,$8,$9,$10,$11,$12,$13)
			 ON CONFLICT(order_id,seller_id) DO NOTHING`,
			id, data.OrderID, data.CustomerID, group.SellerID, group.SellerName, tracking, rawLines,
			data.Contact.Name, data.Contact.Phone, delivery.Address, delivery.City, delivery.PostalCode, delivery.Note)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		row := shipmentRow{sellerShipment: sellerShipment{ID: id, OrderID: data.OrderID, SellerID: group.SellerID,
			SellerName: group.SellerName, Status: "AWAITING_PAYMENT", Courier: "Pantreg", TrackingNumber: tracking,
			Lines: group.Lines}, customerID: data.CustomerID, city: delivery.City}
		out := contracts.NewEvent(ctx, contracts.FulfilmentCreated, "fulfilment", "order", data.OrderID,
			event.CorrelationID, event.ID, fulfilmentData(row), time.Now().UTC())
		if err := queue(ctx, tx, out.ID, out.Key, out, out.OccurredAt); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// moveAll changes every shipment of an order that is in one of from to "to".
func (s *service) moveAll(ctx context.Context, eventID, correlationID, orderID string, from []string, to, paymentMethod string) error {
	if orderID == "" {
		return eventbus.Permanent(errors.New("order event is missing its order ID"))
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if fresh, err := claim(ctx, tx, eventID); err != nil || !fresh {
		if err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	var existing int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM shipments WHERE order_id=$1`, orderID).Scan(&existing); err != nil {
		return err
	}
	if existing == 0 {
		return eventbus.Permanent(errors.New("shipments not found for order outcome"))
	}
	if paymentMethod != "" {
		if _, err := tx.Exec(ctx, `UPDATE shipments SET payment_method=$2 WHERE order_id=$1`, orderID, paymentMethod); err != nil {
			return err
		}
	}
	rows, err := tx.Query(ctx, `UPDATE shipments SET status=$3,updated_at=now()
		WHERE order_id=$1 AND status=ANY($2) RETURNING `+shipmentColumns, orderID, from, to)
	if err != nil {
		return err
	}
	moved, err := scanShipments(rows)
	if err != nil {
		return err
	}
	for _, row := range moved {
		out := contracts.NewEvent(ctx, contracts.FulfilmentUpdated, "fulfilment", "order", orderID, correlationID, eventID,
			fulfilmentData(row), time.Now().UTC())
		if err := queue(ctx, tx, out.ID, out.Key, out, out.OccurredAt); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *service) closeShipments(ctx context.Context, eventID, correlationID, orderID string) error {
	return s.moveAll(ctx, eventID, correlationID, orderID, []string{"AWAITING_PAYMENT", "READY"}, "CANCELLED", "")
}

// markReady releases shipments for dispatch once the order is paid or, for
// cash on delivery, confirmed.
func (s *service) markReady(ctx context.Context, eventID, correlationID, orderID string) error {
	return s.moveAll(ctx, eventID, correlationID, orderID, []string{"AWAITING_PAYMENT"}, "READY", "")
}

// markConfirmed releases a confirmed (unpaid) order for dispatch and records
// how it will be paid.
func (s *service) markConfirmed(ctx context.Context, eventID, correlationID, orderID, paymentMethod string) error {
	return s.moveAll(ctx, eventID, correlationID, orderID, []string{"AWAITING_PAYMENT"}, "READY", strings.ToUpper(strings.TrimSpace(paymentMethod)))
}

func relay(ctx context.Context, db *pgxpool.Pool, brokers []string) {
	eventbus.RunOutboxRelay(ctx, db, brokers)
}
