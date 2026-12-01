package main

import (
	"context"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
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

type invoice struct {
	ID               string        `json:"id"`
	OrderID          string        `json:"orderId"`
	Status           string        `json:"status"`
	DocumentType     string        `json:"documentType"`
	IssuerName       string        `json:"issuerName"`
	TotalMinor       int64         `json:"totalMinor"`
	VATMinor         int64         `json:"vatMinor"`
	Currency         string        `json:"currency"`
	CreatedAt        time.Time     `json:"createdAt"`
	Number           string        `json:"number,omitempty"`
	IssuedAt         *time.Time    `json:"issuedAt,omitempty"`
	RelatedInvoiceID string        `json:"relatedInvoiceId,omitempty"`
	FiscalStatus     string        `json:"fiscalStatus"`
	Lines            []invoiceLine `json:"lines,omitempty"`
}

type invoiceLine struct {
	ProductID      string `json:"productId"`
	Description    string `json:"description"`
	Quantity       int    `json:"quantity"`
	UnitPriceMinor int64  `json:"unitPriceMinor"`
	DiscountMinor  int64  `json:"discountMinor"`
	VATRateBps     int64  `json:"vatRateBps"`
	VATMinor       int64  `json:"vatMinor"`
	TotalMinor     int64  `json:"totalMinor"`
}

const invoiceColumns = `id,order_id,status,document_type,issuer_name,total_minor,vat_minor,currency,created_at,
	COALESCE(invoice_number,''),issued_at,COALESCE(related_invoice_id,''),fiscal_status`

func scanInvoice(row interface{ Scan(...any) error }) (invoice, error) {
	var item invoice
	err := row.Scan(&item.ID, &item.OrderID, &item.Status, &item.DocumentType, &item.IssuerName, &item.TotalMinor, &item.VATMinor,
		&item.Currency, &item.CreatedAt, &item.Number, &item.IssuedAt, &item.RelatedInvoiceID, &item.FiscalStatus)
	return item, err
}

type app struct{ db *pgxpool.Pool }

func main() {
	ctx, stop := httpx.NewSignalContext()
	defer stop()
	db, err := dbx.NewPool(ctx, required("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err = dbx.Ping(ctx, db); err != nil {
		log.Fatal(err)
	}
	if err := migrate.Apply(ctx, db, migrations, "migrations"); err != nil {
		log.Fatal(err)
	}
	a := &app{db: db}
	brokers := strings.Split(required("KAFKA_BOOTSTRAP_SERVERS"), ",")
	go consumeOrders(ctx, a, brokers)
	go consumeOrderPaid(ctx, a, brokers)
	go consumeRefunds(ctx, a, brokers)
	go consumeSellers(ctx, a, brokers)
	go relay(ctx, db, brokers)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.health)
	mux.HandleFunc("GET /livez", httpx.Liveness)
	mux.HandleFunc("GET /readyz", a.health)
	mux.HandleFunc("GET /v1/invoices", a.list)
	mux.HandleFunc("GET /v1/invoices/{id}", a.get)
	mux.HandleFunc("GET /v1/invoices/{id}/pdf", a.pdf)
	if err := httpx.Serve(ctx, httpx.NewServer(":8092", httpx.Correlation(principal.Protect(httpx.WithPoolAndOutboxMetrics(mux, os.Getenv("METRICS_TOKEN"), db))))); err != nil {
		log.Fatal(err)
	}
}

func required(key string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	log.Fatalf("%s is required", key)
	return ""
}

func (a *app) health(w http.ResponseWriter, r *http.Request) {
	if dbx.Ping(r.Context(), a.db) != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func consumeOrders(ctx context.Context, a *app, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.orders.v1", "invoicing-orders-v1", func(ctx context.Context, raw []byte) error {
		var event contracts.Event[contracts.OrderPlacedData]
		if err := json.Unmarshal(raw, &event); err != nil {
			return err
		}
		if event.Type != contracts.OrderPlaced {
			return nil
		}
		if !validOrder(event.Data) {
			return eventbus.Permanent(errors.New("invalid order data for invoice"))
		}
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
		if err := createDrafts(ctx, tx, event.Data); err != nil {
			return err
		}
		if err := issueDraftsForOrder(ctx, tx, event.Data.OrderID, event.CorrelationID); err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		log.Printf("invoice consumer stopped: %v", err)
	}
}

func validOrder(order contracts.OrderPlacedData) bool {
	if order.OrderID == "" || order.CustomerID == "" || order.TotalMinor < 0 || len(order.Currency) != 3 {
		return false
	}
	for _, line := range orderLines(order) {
		if line.ProductID == "" || line.Quantity < 1 || line.UnitPriceMinor < 0 {
			return false
		}
	}
	return len(orderLines(order)) > 0
}

func orderLines(order contracts.OrderPlacedData) []contracts.OrderLineData {
	if len(order.Lines) > 0 {
		return order.Lines
	}
	if order.Quantity < 1 {
		return nil
	}
	return []contracts.OrderLineData{{ProductID: order.ProductID, Quantity: order.Quantity, UnitPriceMinor: order.TotalMinor / int64(order.Quantity)}}
}

func (a *app) list(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, http.StatusUnauthorized, "authenticated customer is required")
		return
	}
	cursorValue := r.URL.Query().Get("cursor")
	if cursorValue == "" {
		cursorValue = r.Header.Get("Cursor")
	}
	cursor, err := parseInvoiceCursor(cursorValue)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid pagination cursor")
		return
	}

	var rows pgx.Rows
	if cursor == nil {
		rows, err = a.db.Query(r.Context(),
			`SELECT `+invoiceColumns+` FROM invoices WHERE customer_id=$1 AND status<>'VOID'
			 ORDER BY created_at DESC,id DESC LIMIT 51`, customerID)
	} else {
		rows, err = a.db.Query(r.Context(),
			`SELECT `+invoiceColumns+` FROM invoices WHERE customer_id=$1 AND status<>'VOID' AND (created_at,id) < ($2,$3)
			 ORDER BY created_at DESC,id DESC LIMIT 51`, customerID, cursor.CreatedAt, cursor.ID)
	}
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	defer rows.Close()
	invoices := []invoice{}
	for rows.Next() {
		item, err := scanInvoice(rows)
		if err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not decode invoice")
			return
		}
		invoices = append(invoices, item)
	}
	if err = rows.Err(); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	if len(invoices) > 50 {
		last := invoices[49]
		invoices = invoices[:50]
		w.Header().Set("X-Next-Cursor", encodeInvoiceCursor(last.CreatedAt, last.ID))
	}
	httpx.JSON(w, http.StatusOK, invoices)
}

type invoiceCursor struct {
	CreatedAt time.Time
	ID        string
}

func encodeInvoiceCursor(createdAt time.Time, id string) string {
	payload := createdAt.UTC().Format(time.RFC3339Nano) + "\n" + id
	return base64.RawURLEncoding.EncodeToString([]byte(payload))
}

func parseInvoiceCursor(cursor string) (*invoiceCursor, error) {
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
	return &invoiceCursor{CreatedAt: createdAt, ID: parts[1]}, nil
}

func (a *app) get(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, http.StatusUnauthorized, "authenticated customer is required")
		return
	}
	item, err := scanInvoice(a.db.QueryRow(r.Context(), "SELECT "+invoiceColumns+" FROM invoices WHERE id=$1 AND customer_id=$2", r.PathValue("id"), customerID))
	if err != nil {
		status, message := invoiceLookupError(err)
		httpx.Error(w, status, message)
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT product_id,description,quantity,unit_price_minor,discount_minor,vat_rate_bps,vat_minor,line_total_minor
		FROM invoice_lines WHERE invoice_id=$1 ORDER BY CASE WHEN product_id='SHIPPING' THEN 1 ELSE 0 END, product_id`, item.ID)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var line invoiceLine
		if err = rows.Scan(&line.ProductID, &line.Description, &line.Quantity, &line.UnitPriceMinor, &line.DiscountMinor,
			&line.VATRateBps, &line.VATMinor, &line.TotalMinor); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not decode invoice line")
			return
		}
		item.Lines = append(item.Lines, line)
	}
	if err = rows.Err(); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	httpx.JSON(w, http.StatusOK, item)
}

func invoiceLookupError(err error) (int, string) {
	if errors.Is(err, pgx.ErrNoRows) {
		return http.StatusNotFound, "invoice not found"
	}
	return http.StatusServiceUnavailable, "database unavailable"
}

func (a *app) pdf(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, http.StatusUnauthorized, "authenticated customer is required")
		return
	}
	var number string
	var content []byte
	err := a.db.QueryRow(r.Context(), "SELECT invoice_number,pdf_content FROM invoices WHERE id=$1 AND customer_id=$2 AND status='ISSUED'", r.PathValue("id"), customerID).Scan(&number, &content)
	if err != nil {
		status, message := invoiceLookupError(err)
		httpx.Error(w, status, message)
		return
	}
	if len(content) == 0 {
		httpx.Error(w, http.StatusNotFound, "issued invoice PDF not found")
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+number+".pdf\"")
	w.Header().Set("Content-Length", strconv.Itoa(len(content)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content)
}
