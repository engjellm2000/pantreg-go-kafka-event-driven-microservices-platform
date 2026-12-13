package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/audit"
	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/ids"
	"github.com/shopclass/commerce/platform/staff"
)

// payout is money owed to a seller that finance sends by bank transfer:
// CREATED (debited from the seller's available balance), then PAID with the
// transfer's bank reference, or CANCELLED with the amount returned.
type payout struct {
	ID            string     `json:"id"`
	SellerID      string     `json:"sellerId"`
	AmountMinor   int64      `json:"amountMinor"`
	Currency      string     `json:"currency"`
	Status        string     `json:"status"`
	BankReference string     `json:"bankReference,omitempty"`
	Note          string     `json:"note,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
	PaidAt        *time.Time `json:"paidAt,omitempty"`
}

const payoutColumns = `id,seller_id,amount_minor,currency,status,COALESCE(bank_reference,''),COALESCE(note,''),created_at,updated_at,paid_at`

func scanPayout(row interface{ Scan(...any) error }, extra ...any) (payout, error) {
	var p payout
	err := row.Scan(append([]any{&p.ID, &p.SellerID, &p.AmountMinor, &p.Currency, &p.Status, &p.BankReference, &p.Note,
		&p.CreatedAt, &p.UpdatedAt, &p.PaidAt}, extra...)...)
	return p, err
}

type payoutRequest struct {
	SellerID    string `json:"sellerId"`
	AmountMinor int64  `json:"amountMinor"`
	Currency    string `json:"currency"`
}

func actorID(r *http.Request) string { return strings.TrimSpace(r.Header.Get("X-Customer-ID")) }

func money(minor int64, currency string) string {
	return fmt.Sprintf("%d.%02d %s", minor/100, minor%100, currency)
}

// createPayout debits a seller's available balance into a new payout. The
// Idempotency-Key header makes a double click or a retry return the payout
// the first request created instead of paying twice.
func (s *service) createPayout(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.PayoutsManage) {
		return
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" || len(key) > 128 {
		httpx.Error(w, http.StatusBadRequest, "an Idempotency-Key header is required")
		return
	}
	var req payoutRequest
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil {
		httpx.Error(w, http.StatusBadRequest, "seller, positive amount and currency are required")
		return
	}
	req.SellerID, req.Currency = strings.TrimSpace(req.SellerID), strings.ToUpper(strings.TrimSpace(req.Currency))
	if req.SellerID == "" || len(req.SellerID) > 128 || req.AmountMinor <= 0 || len(req.Currency) != 3 {
		httpx.Error(w, http.StatusBadRequest, "seller, positive amount and currency are required")
		return
	}
	sum := sha256.Sum256(fmt.Appendf(nil, "%s\n%d\n%s", req.SellerID, req.AmountMinor, req.Currency))
	hash := hex.EncodeToString(sum[:])
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	// A concurrent request with the same key waits here until the first one
	// commits, then finds its payout below.
	created, err := scanPayout(tx.QueryRow(r.Context(), `INSERT INTO payout_batches(id,seller_id,amount_minor,currency,status,idempotency_key,request_hash,created_by)
		VALUES($1,$2,$3,$4,'CREATED',$5,$6,$7) ON CONFLICT (idempotency_key) DO NOTHING RETURNING `+payoutColumns,
		ids.New(), req.SellerID, req.AmountMinor, req.Currency, key, hash, actorID(r)))
	if errors.Is(err, pgx.ErrNoRows) {
		var storedHash string
		existing, err := scanPayout(tx.QueryRow(r.Context(), `SELECT `+payoutColumns+`,COALESCE(request_hash,'') FROM payout_batches
			WHERE idempotency_key=$1`, key), &storedHash)
		if err != nil {
			httpx.Error(w, http.StatusServiceUnavailable, "could not read the existing payout")
			return
		}
		if storedHash != hash {
			httpx.Error(w, http.StatusConflict, "idempotency key reused with a different request")
			return
		}
		httpx.JSON(w, http.StatusOK, existing)
		return
	}
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not create payout")
		return
	}
	reserved, err := tx.Exec(r.Context(), `UPDATE seller_balances SET available_minor=available_minor-$3,updated_at=now()
		WHERE seller_id=$1 AND currency=$2 AND available_minor>=$3`, req.SellerID, req.Currency, req.AmountMinor)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not reserve payout")
		return
	}
	if reserved.RowsAffected() != 1 {
		httpx.Error(w, http.StatusConflict, "insufficient available balance")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO ledger_entries(id,seller_id,entry_type,amount_minor,currency,reference_id)
		VALUES($1,$2,'PAYOUT',$3,$4,$5)`, ids.New(), req.SellerID, -req.AmountMinor, req.Currency, created.ID); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not record payout")
		return
	}
	if err = queueSettlement(r.Context(), tx, r, contracts.SettlementCreated, created); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not queue payout")
		return
	}
	if err = audit.Record(r.Context(), tx, r, "settlements", "payout.create", "payout", created.ID,
		"seller "+created.SellerID+": "+money(created.AmountMinor, created.Currency)); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not record the activity log")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not commit payout")
		return
	}
	httpx.JSON(w, http.StatusCreated, created)
}

var payoutStatuses = map[string]bool{"CREATED": true, "PAID": true, "FAILED": true, "CANCELLED": true}

func (s *service) listPayouts(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.PayoutsManage) {
		return
	}
	status := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("status")))
	if status != "" && !payoutStatuses[status] {
		httpx.Error(w, http.StatusBadRequest, "unknown payout status")
		return
	}
	rows, err := s.db.Query(r.Context(), `SELECT `+payoutColumns+` FROM payout_batches
		WHERE ($1='' OR status=$1) AND ($2='' OR seller_id=$2) ORDER BY created_at DESC,id DESC LIMIT 100`,
		status, strings.TrimSpace(r.URL.Query().Get("sellerId")))
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read payouts")
		return
	}
	items, err := collectPayouts(rows)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read payouts")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func collectPayouts(rows pgx.Rows) ([]payout, error) {
	defer rows.Close()
	items := []payout{}
	for rows.Next() {
		p, err := scanPayout(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, p)
	}
	return items, rows.Err()
}

// sellerPayouts is the seller's own payout history, without staff notes.
func (s *service) sellerPayouts(ctx context.Context, sellerID string) ([]payout, error) {
	rows, err := s.db.Query(ctx, `SELECT `+payoutColumns+` FROM payout_batches WHERE seller_id=$1
		ORDER BY created_at DESC,id DESC LIMIT 50`, sellerID)
	if err != nil {
		return nil, err
	}
	items, err := collectPayouts(rows)
	for i := range items {
		items[i].Note = ""
	}
	return items, err
}

// markPayoutPaid records the bank transfer that paid an open payout.
func (s *service) markPayoutPaid(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.PayoutsManage) {
		return
	}
	var req struct {
		BankReference string `json:"bankReference"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req)
	reference := strings.TrimSpace(req.BankReference)
	if length := utf8.RuneCountInString(reference); length < 3 || length > 64 {
		httpx.Error(w, http.StatusBadRequest, "a bank reference of 3 to 64 characters is required")
		return
	}
	s.closePayout(w, r, "payout.paid", reference, func(ctx context.Context, tx pgx.Tx) (payout, error) {
		return scanPayout(tx.QueryRow(ctx, `UPDATE payout_batches SET status='PAID',bank_reference=$2,paid_at=now(),decided_by=$3,updated_at=now()
			WHERE id=$1 AND status='CREATED' RETURNING `+payoutColumns, r.PathValue("id"), reference, actorID(r)))
	})
}

// cancelPayout cancels an open payout and returns its amount to the seller's
// available balance, with a CORRECTION ledger entry.
func (s *service) cancelPayout(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.PayoutsManage) {
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req)
	reason := strings.TrimSpace(req.Reason)
	if length := utf8.RuneCountInString(reason); length < 3 || length > 500 {
		httpx.Error(w, http.StatusBadRequest, "a reason of 3 to 500 characters is required")
		return
	}
	s.closePayout(w, r, "payout.cancel", reason, func(ctx context.Context, tx pgx.Tx) (payout, error) {
		p, err := scanPayout(tx.QueryRow(ctx, `UPDATE payout_batches SET status='CANCELLED',note=$2,decided_by=$3,updated_at=now()
			WHERE id=$1 AND status='CREATED' RETURNING `+payoutColumns, r.PathValue("id"), reason, actorID(r)))
		if err != nil {
			return p, err
		}
		returned, err := tx.Exec(ctx, `UPDATE seller_balances SET available_minor=available_minor+$3,updated_at=now()
			WHERE seller_id=$1 AND currency=$2`, p.SellerID, p.Currency, p.AmountMinor)
		if err != nil {
			return p, err
		}
		if returned.RowsAffected() != 1 {
			return p, fmt.Errorf("no %s balance for seller %s", p.Currency, p.SellerID)
		}
		_, err = tx.Exec(ctx, `INSERT INTO ledger_entries(id,seller_id,entry_type,amount_minor,currency,reference_id)
			VALUES($1,$2,'CORRECTION',$3,$4,$5)`, ids.New(), p.SellerID, p.AmountMinor, p.Currency, p.ID)
		return p, err
	})
}

// closePayout runs one decision on an open payout, announces it
// (SettlementUpdated) and records it in the activity log, in one transaction.
func (s *service) closePayout(w http.ResponseWriter, r *http.Request, action, note string, decide func(context.Context, pgx.Tx) (payout, error)) {
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	p, err := decide(r.Context(), tx)
	if errors.Is(err, pgx.ErrNoRows) {
		var exists bool
		if err := s.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM payout_batches WHERE id=$1)`, r.PathValue("id")).Scan(&exists); err != nil {
			httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
			return
		}
		if !exists {
			httpx.Error(w, http.StatusNotFound, "payout not found")
			return
		}
		httpx.Error(w, http.StatusConflict, "payout is not open")
		return
	}
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not update payout")
		return
	}
	if err := queueSettlement(r.Context(), tx, r, contracts.SettlementUpdated, p); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not queue payout update")
		return
	}
	if err := audit.Record(r.Context(), tx, r, "settlements", action, "payout", p.ID, note); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not record the activity log")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not update payout")
		return
	}
	httpx.JSON(w, http.StatusOK, p)
}

func queueSettlement(ctx context.Context, tx pgx.Tx, r *http.Request, eventType string, p payout) error {
	event := contracts.NewEvent(ctx, eventType, "settlements", "payout", p.ID, httpx.CorrelationID(r), "",
		contracts.SettlementData{BatchID: p.ID, SellerID: p.SellerID, AmountMinor: p.AmountMinor, Currency: p.Currency,
			Status: p.Status, BankReference: p.BankReference, Note: p.Note}, time.Now().UTC())
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)`,
		event.ID, "commerce.settlements.v1", event.Key, payload, event.OccurredAt)
	return err
}
