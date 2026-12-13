package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/staff"
)

const adminOrderPageSize = 50

var orderStatuses = map[string]bool{
	"PENDING_INVENTORY": true, "PENDING_FRAUD_REVIEW": true, "PENDING_PAYMENT": true, "PENDING_FINANCE_APPROVAL": true,
	"CONFIRMED": true, "PAID": true, "FAILED": true, "CANCELLED": true, "REFUND_REQUESTED": true, "REFUNDED": true,
}

type adminOrderItem struct {
	ID            string    `json:"id"`
	Status        string    `json:"status"`
	PaymentMethod string    `json:"paymentMethod"`
	FraudDecision string    `json:"fraudDecision"`
	TotalMinor    int64     `json:"totalMinor"`
	Currency      string    `json:"currency"`
	CreatedAt     time.Time `json:"createdAt"`
	ContactName   string    `json:"contactName"`
	ContactEmail  string    `json:"contactEmail"`
	ContactPhone  string    `json:"contactPhone"`
	DeliveryCity  string    `json:"deliveryCity"`
	ItemCount     int64     `json:"itemCount"`
}

type adminOrderPage struct {
	Items      []adminOrderItem `json:"items"`
	NextCursor string           `json:"nextCursor"`
}

type adminOrderLine struct {
	ProductID      string `json:"productId"`
	Name           string `json:"name"`
	Quantity       int    `json:"quantity"`
	UnitPriceMinor int64  `json:"unitPriceMinor"`
	MerchantID     string `json:"merchantId"`
	MerchantName   string `json:"merchantName"`
}

type adminOrderDetail struct {
	ID                        string                        `json:"id"`
	CheckoutID                string                        `json:"checkoutId,omitempty"`
	CustomerID                string                        `json:"customerId"`
	PaymentMethod             string                        `json:"paymentMethod"`
	Status                    string                        `json:"status"`
	FraudDecision             string                        `json:"fraudDecision"`
	TotalMinor                int64                         `json:"totalMinor"`
	Currency                  string                        `json:"currency"`
	Breakdown                 *contracts.PriceBreakdownData `json:"breakdown,omitempty"`
	CapturedProviderReference string                        `json:"capturedProviderReference,omitempty"`
	CreatedAt                 time.Time                     `json:"createdAt"`
	UpdatedAt                 time.Time                     `json:"updatedAt"`
	Contact                   struct {
		Name  string `json:"name"`
		Email string `json:"email"`
		Phone string `json:"phone"`
	} `json:"contact"`
	Delivery struct {
		Address    string `json:"address"`
		City       string `json:"city"`
		PostalCode string `json:"postalCode"`
		Note       string `json:"note,omitempty"`
	} `json:"delivery"`
	Lines []adminOrderLine `json:"lines"`
}

type orderPeriod struct {
	Count      int64 `json:"count"`
	TotalMinor int64 `json:"totalMinor"`
	PaidCount  int64 `json:"paidCount"`
}

type adminOrderSummaryResponse struct {
	ByStatus  map[string]int64 `json:"byStatus"`
	Today     orderPeriod      `json:"today"`
	Last7Days orderPeriod      `json:"last7Days"`
	Currency  string           `json:"currency"`
}

func isHex(value string) bool {
	for _, c := range value {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return value != ""
}

// classifyOrderQuery reads a staff search: a full order ID, the eight-character
// number customers see (#ABCD1234), an email, or a phone number (matched on its
// last eight digits so +383 44… and 044… find the same order).
func classifyOrderQuery(q string) (kind, value string, ok bool) {
	q = strings.TrimPrefix(strings.TrimSpace(q), "#")
	switch {
	case q == "":
		return "", "", true
	case len(q) == 32 && isHex(q):
		return "id", strings.ToLower(q), true
	case len(q) == 8 && isHex(q):
		return "prefix", strings.ToLower(q), true
	case strings.Contains(q, "@"):
		return "email", strings.ToLower(q), true
	}
	digits := strings.Map(func(r rune) rune {
		if strings.ContainsRune(" +-()", r) {
			return -1
		}
		return r
	}, q)
	if len(digits) >= 8 && strings.Trim(digits, "0123456789") == "" {
		return "phone", digits[len(digits)-8:], true
	}
	return "", "", false
}

// adminOrders searches all orders for staff, newest first.
func (a *app) adminOrders(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.OrdersRead) {
		return
	}
	query := r.URL.Query()
	kind, value, ok := classifyOrderQuery(query.Get("q"))
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "search by order number, email or phone")
		return
	}
	status := strings.ToUpper(strings.TrimSpace(query.Get("status")))
	if status != "" && !orderStatuses[status] {
		httpx.Error(w, http.StatusBadRequest, "unknown order status")
		return
	}
	cursor, err := parseOrderCursor(query.Get("cursor"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid pagination cursor")
		return
	}

	conditions, args := []string{"TRUE"}, []any{}
	add := func(condition string, value any) {
		args = append(args, value)
		conditions = append(conditions, fmt.Sprintf(condition, len(args)))
	}
	switch kind {
	case "id":
		add("o.id=$%d", value)
	case "prefix":
		add("o.id LIKE $%d || '%%'", value)
	case "email":
		add("lower(o.contact_email)=$%d", value)
	case "phone":
		add(`right(regexp_replace(o.contact_phone,'\D','','g'),8)=$%d`, value)
	}
	if status != "" {
		add("o.status=$%d", status)
	}
	if cursor != nil {
		args = append(args, cursor.CreatedAt, cursor.ID)
		conditions = append(conditions, fmt.Sprintf("(o.created_at,o.id) < ($%d,$%d)", len(args)-1, len(args)))
	}
	rows, err := a.db.Query(r.Context(), `SELECT o.id,o.status,o.payment_method,o.fraud_decision,o.total_minor,o.currency,o.created_at,
		COALESCE(o.contact_name,''),COALESCE(o.contact_email,''),COALESCE(o.contact_phone,''),COALESCE(o.delivery_city,''),
		(SELECT COALESCE(sum(l.quantity),0) FROM order_lines l WHERE l.order_id=o.id)
		FROM orders o WHERE `+strings.Join(conditions, " AND ")+`
		ORDER BY o.created_at DESC,o.id DESC LIMIT `+fmt.Sprint(adminOrderPageSize+1), args...)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	defer rows.Close()
	page := adminOrderPage{Items: []adminOrderItem{}}
	for rows.Next() {
		var item adminOrderItem
		if err := rows.Scan(&item.ID, &item.Status, &item.PaymentMethod, &item.FraudDecision, &item.TotalMinor, &item.Currency,
			&item.CreatedAt, &item.ContactName, &item.ContactEmail, &item.ContactPhone, &item.DeliveryCity, &item.ItemCount); err != nil {
			httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
			return
		}
		page.Items = append(page.Items, item)
	}
	if rows.Err() != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	if len(page.Items) > adminOrderPageSize {
		page.Items = page.Items[:adminOrderPageSize]
		last := page.Items[adminOrderPageSize-1]
		page.NextCursor = encodeOrderCursor(last.CreatedAt, last.ID)
	}
	httpx.JSON(w, http.StatusOK, page)
}

// adminOrder returns one order with its contact, delivery and lines.
func (a *app) adminOrder(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.OrdersRead) {
		return
	}
	var d adminOrderDetail
	var breakdown []byte
	err := a.db.QueryRow(r.Context(), `SELECT id,COALESCE(checkout_id,''),customer_id,payment_method,status,fraud_decision,
		total_minor,currency,breakdown,COALESCE(captured_provider_reference,''),created_at,updated_at,
		COALESCE(contact_name,''),COALESCE(contact_email,''),COALESCE(contact_phone,''),
		COALESCE(delivery_address,''),COALESCE(delivery_city,''),COALESCE(delivery_postal_code,''),COALESCE(delivery_note,'')
		FROM orders WHERE id=$1`, r.PathValue("id")).Scan(&d.ID, &d.CheckoutID, &d.CustomerID, &d.PaymentMethod, &d.Status,
		&d.FraudDecision, &d.TotalMinor, &d.Currency, &breakdown, &d.CapturedProviderReference, &d.CreatedAt, &d.UpdatedAt,
		&d.Contact.Name, &d.Contact.Email, &d.Contact.Phone, &d.Delivery.Address, &d.Delivery.City, &d.Delivery.PostalCode, &d.Delivery.Note)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "order not found")
		return
	}
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	if len(breakdown) > 0 {
		d.Breakdown = &contracts.PriceBreakdownData{}
		if json.Unmarshal(breakdown, d.Breakdown) != nil {
			d.Breakdown = nil
		}
	}
	rows, err := a.db.Query(r.Context(), `SELECT product_id,product_name,quantity,unit_price_minor,COALESCE(merchant_id,''),COALESCE(merchant_name,'')
		FROM order_lines WHERE order_id=$1 ORDER BY product_name,product_id`, d.ID)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	defer rows.Close()
	d.Lines = []adminOrderLine{}
	for rows.Next() {
		var line adminOrderLine
		if err := rows.Scan(&line.ProductID, &line.Name, &line.Quantity, &line.UnitPriceMinor, &line.MerchantID, &line.MerchantName); err != nil {
			httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
			return
		}
		d.Lines = append(d.Lines, line)
	}
	if rows.Err() != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	httpx.JSON(w, http.StatusOK, d)
}

// adminOrderSummary counts orders by status and reports today's and the last
// seven calendar days' orders (Kosovo time), leaving out failed and
// cancelled ones.
func (a *app) adminOrderSummary(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.OrdersRead) {
		return
	}
	summary := adminOrderSummaryResponse{ByStatus: map[string]int64{}, Currency: "EUR"}
	rows, err := a.db.Query(r.Context(), `SELECT status,count(*) FROM orders GROUP BY status`)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	for rows.Next() {
		var status string
		var count int64
		if err := rows.Scan(&status, &count); err != nil {
			rows.Close()
			httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
			return
		}
		summary.ByStatus[status] = count
	}
	rows.Close()
	if rows.Err() != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	err = a.db.QueryRow(r.Context(), `WITH bounds AS (
		  SELECT date_trunc('day', now() AT TIME ZONE 'Europe/Belgrade') AT TIME ZONE 'Europe/Belgrade' AS today)
		SELECT count(*) FILTER (WHERE o.created_at >= b.today),
		       COALESCE(sum(o.total_minor) FILTER (WHERE o.created_at >= b.today),0),
		       count(*) FILTER (WHERE o.created_at >= b.today AND o.status='PAID'),
		       count(*), COALESCE(sum(o.total_minor),0), count(*) FILTER (WHERE o.status='PAID')
		FROM orders o, bounds b
		WHERE o.created_at >= b.today - interval '6 days' AND o.status NOT IN ('FAILED','CANCELLED') AND o.currency='EUR'`).
		Scan(&summary.Today.Count, &summary.Today.TotalMinor, &summary.Today.PaidCount,
			&summary.Last7Days.Count, &summary.Last7Days.TotalMinor, &summary.Last7Days.PaidCount)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	httpx.JSON(w, http.StatusOK, summary)
}
