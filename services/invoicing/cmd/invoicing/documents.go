package main

import (
	"net/http"
	"strconv"
	"time"

	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/ordertracking"
)

// Guests have no account to download invoices from. The invoice and credit
// note emails sent to a guest carry a signed documents link instead (see
// platform/ordertracking); these endpoints list and download the issued
// documents of the one order it names. Anything else answers 404.

func (a *app) documentsOrder(w http.ResponseWriter, r *http.Request) (string, bool) {
	w.Header().Set("Cache-Control", "no-store")
	orderID, ok := ordertracking.VerifyDocuments(ordertracking.Secret(), r.URL.Query().Get("t"), time.Now())
	if !ok {
		httpx.Error(w, http.StatusNotFound, "document link is invalid or has expired")
	}
	return orderID, ok
}

func (a *app) linkedDocuments(w http.ResponseWriter, r *http.Request) {
	orderID, ok := a.documentsOrder(w, r)
	if !ok {
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT `+invoiceColumns+` FROM invoices
		WHERE order_id=$1 AND status='ISSUED' ORDER BY issued_at, id LIMIT 50`, orderID)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	defer rows.Close()
	documents := []invoice{}
	for rows.Next() {
		item, err := scanInvoice(rows)
		if err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not decode invoice")
			return
		}
		documents = append(documents, item)
	}
	if err = rows.Err(); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	httpx.JSON(w, http.StatusOK, documents)
}

func (a *app) linkedDocumentPDF(w http.ResponseWriter, r *http.Request) {
	orderID, ok := a.documentsOrder(w, r)
	if !ok {
		return
	}
	var number string
	var content []byte
	err := a.db.QueryRow(r.Context(), `SELECT invoice_number,pdf_content FROM invoices
		WHERE id=$1 AND order_id=$2 AND status='ISSUED'`, r.PathValue("id"), orderID).Scan(&number, &content)
	if err != nil {
		status, message := invoiceLookupError(err)
		httpx.Error(w, status, message)
		return
	}
	writePDF(w, number, content)
}

func writePDF(w http.ResponseWriter, number string, content []byte) {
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
