package main

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/staff"
)

const adminShipmentPageSize = 50

var shipmentFilterStatuses = map[string]bool{
	"AWAITING_PAYMENT": true, "READY": true, "DISPATCHED": true, "IN_TRANSIT": true, "DELIVERED": true, "CANCELLED": true,
}

type adminShipment struct {
	ID             string    `json:"id"`
	OrderID        string    `json:"orderId"`
	SellerID       string    `json:"sellerId"`
	SellerName     string    `json:"sellerName"`
	Status         string    `json:"status"`
	PaymentMethod  string    `json:"paymentMethod,omitempty"`
	Courier        string    `json:"courier"`
	TrackingNumber string    `json:"trackingNumber"`
	RecipientName  string    `json:"recipientName"`
	RecipientPhone string    `json:"recipientPhone"`
	Address        string    `json:"address"`
	City           string    `json:"city"`
	PostalCode     string    `json:"postalCode"`
	ItemCount      int64     `json:"itemCount"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type adminShipmentPage struct {
	Items      []adminShipment `json:"items"`
	NextCursor string          `json:"nextCursor"`
}

// adminShipments lists shipments for staff. Shipments still being worked
// (ready, dispatched, in transit) come oldest first, so the longest-waiting
// parcel is on top; every other view is newest first.
func (s *service) adminShipments(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.ShipmentsRead) {
		return
	}
	query := r.URL.Query()
	status := strings.ToUpper(strings.TrimSpace(query.Get("status")))
	if status != "" && !shipmentFilterStatuses[status] {
		httpx.Error(w, http.StatusBadRequest, "unknown shipment status")
		return
	}
	cursor, err := parseReturnCursor(query.Get("cursor"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid pagination cursor")
		return
	}
	direction, after := "DESC", "<"
	if status == "READY" || status == "DISPATCHED" || status == "IN_TRANSIT" {
		direction, after = "ASC", ">"
	}
	where := "($1='' OR status=$1) AND ($2='' OR order_id=$2)"
	args := []any{status, strings.TrimSpace(query.Get("orderId"))}
	if cursor != nil {
		where += " AND (created_at,id) " + after + " ($3,$4)"
		args = append(args, cursor.CreatedAt, cursor.ID)
	}
	rows, err := s.db.Query(r.Context(), `SELECT id,order_id,seller_id,seller_name,status,COALESCE(payment_method,''),courier,
		COALESCE(tracking_number,''),recipient_name,recipient_phone,address,city,postal_code,
		(SELECT COALESCE(sum((line->>'quantity')::int),0) FROM jsonb_array_elements(lines) AS line),created_at,updated_at
		FROM shipments WHERE `+where+`
		ORDER BY created_at `+direction+`,id `+direction+` LIMIT `+strconv.Itoa(adminShipmentPageSize+1), args...)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	defer rows.Close()
	page := adminShipmentPage{Items: []adminShipment{}}
	for rows.Next() {
		var item adminShipment
		if err := rows.Scan(&item.ID, &item.OrderID, &item.SellerID, &item.SellerName, &item.Status, &item.PaymentMethod,
			&item.Courier, &item.TrackingNumber, &item.RecipientName, &item.RecipientPhone, &item.Address, &item.City,
			&item.PostalCode, &item.ItemCount, &item.CreatedAt, &item.UpdatedAt); err != nil {
			httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
			return
		}
		page.Items = append(page.Items, item)
	}
	if rows.Err() != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	if len(page.Items) > adminShipmentPageSize {
		page.Items = page.Items[:adminShipmentPageSize]
		last := page.Items[adminShipmentPageSize-1]
		page.NextCursor = encodeReturnCursor(last.CreatedAt, last.ID)
	}
	httpx.JSON(w, http.StatusOK, page)
}

// clearRefundAccounts removes the IBAN and account holder of returns closed
// more than 90 days ago (received, or rejected); the last four characters
// stay so staff can still tell which account a refund went to.
func (s *service) clearRefundAccounts(ctx context.Context) (int64, error) {
	tag, err := s.db.Exec(ctx, `UPDATE return_requests SET refund_iban=NULL,refund_account_holder=NULL
		WHERE refund_iban IS NOT NULL AND (
		  (status='RECEIVED' AND received_at < now()-interval '90 days') OR
		  (status='REJECTED' AND decided_at < now()-interval '90 days'))`)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// clearRefundAccountsLoop runs clearRefundAccounts at start-up and every six hours.
func (s *service) clearRefundAccountsLoop(ctx context.Context) {
	ticker := time.NewTicker(6 * time.Hour)
	defer ticker.Stop()
	for {
		if cleared, err := s.clearRefundAccounts(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("could not clear old refund accounts", "error", err)
		} else if cleared > 0 {
			slog.Info("cleared old refund accounts", "count", cleared)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
