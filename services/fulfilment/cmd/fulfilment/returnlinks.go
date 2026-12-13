package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/ordertracking"
)

// Guests have no account to request a return from. The emails that reach a
// guest once the order is delivered (delivered, invoice, refund) carry a
// signed documents link (see platform/ordertracking); with it, these
// endpoints show the order's return status and open a return request on the
// guest's behalf, with the same checks as a signed-in customer. Plain
// tracking links, which can be forwarded to see where an order is, cannot.

type linkedReturnView struct {
	Delivered bool           `json:"delivered"`
	ReturnBy  string         `json:"returnBy,omitempty"`
	Request   *returnRequest `json:"request"`
	// NeedsRefundAccount: a cash order, refunded to an IBAN the guest gives.
	NeedsRefundAccount bool `json:"needsRefundAccount"`
}

// linkedOrder resolves a documents link to its order and the customer who
// placed it (a guest ID), answering 404 for anything else.
func (s *service) linkedOrder(w http.ResponseWriter, r *http.Request) (orderID, customerID string, ok bool) {
	w.Header().Set("Cache-Control", "no-store")
	orderID, ok = ordertracking.VerifyDocuments(ordertracking.Secret(), r.URL.Query().Get("t"), time.Now())
	if !ok {
		httpx.Error(w, http.StatusNotFound, "return link is invalid or has expired")
		return "", "", false
	}
	err := s.db.QueryRow(r.Context(), `SELECT customer_id FROM shipments WHERE order_id=$1 ORDER BY id LIMIT 1`, orderID).Scan(&customerID)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "delivered order not found")
		return "", "", false
	}
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return "", "", false
	}
	return orderID, customerID, true
}

func (s *service) linkedReturn(w http.ResponseWriter, r *http.Request) {
	orderID, customerID, ok := s.linkedOrder(w, r)
	if !ok {
		return
	}
	var view linkedReturnView
	var lastDelivered *time.Time
	if err := s.db.QueryRow(r.Context(), `SELECT bool_or(status='DELIVERED'), max(delivered_at), COALESCE(bool_or(payment_method='COD'),false)
		FROM shipments WHERE order_id=$1 AND customer_id=$2`, orderID, customerID).Scan(&view.Delivered, &lastDelivered, &view.NeedsRefundAccount); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	if lastDelivered != nil {
		view.ReturnBy = lastDelivered.Add(returnWindow).UTC().Format(time.RFC3339)
	}
	request, err := scanReturnRequest(s.db.QueryRow(r.Context(), `SELECT `+returnColumns+` FROM return_requests
		WHERE order_id=$1 AND customer_id=$2 ORDER BY created_at DESC, id DESC LIMIT 1`, orderID, customerID))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	default:
		request.CustomerID = ""
		request.DecidedBy = ""
		view.Request = &request
	}
	httpx.JSON(w, http.StatusOK, view)
}

func (s *service) createLinkedReturn(w http.ResponseWriter, r *http.Request) {
	orderID, customerID, ok := s.linkedOrder(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
	var request returnCreateRequest
	if json.NewDecoder(r.Body).Decode(&request) != nil {
		httpx.Error(w, http.StatusBadRequest, "valid return reason is required")
		return
	}
	// The link names the order; an order ID in the body is ignored.
	request.OrderID = orderID
	result, status, message := s.requestReturn(r.Context(), customerID, httpx.CorrelationID(r), request)
	if status != http.StatusCreated {
		httpx.Error(w, status, message)
		return
	}
	result.CustomerID = ""
	httpx.JSON(w, http.StatusCreated, result)
}
