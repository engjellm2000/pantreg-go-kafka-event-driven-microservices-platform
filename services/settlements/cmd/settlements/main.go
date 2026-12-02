package main

import (
	"context"
	"embed"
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
	"github.com/shopclass/commerce/platform/ids"
	"github.com/shopclass/commerce/platform/migrate"
	"github.com/shopclass/commerce/platform/principal"
	"github.com/shopclass/commerce/platform/sellerauth"
)

//go:embed migrations/*.sql
var migrations embed.FS

type balance struct {
	SellerID       string `json:"sellerId"`
	AvailableMinor int64  `json:"availableMinor"`
	PendingMinor   int64  `json:"pendingMinor"`
	Currency       string `json:"currency"`
}

type service struct{ db *pgxpool.Pool }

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
	go consume(ctx, s, brokers)
	go s.releaseLoop(ctx, holdPeriod())

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) { httpx.JSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /readyz", s.health)
	mux.HandleFunc("GET /v1/settlements/balances", s.balances)
	mux.HandleFunc("GET /v1/seller/earnings", s.sellerEarnings)
	mux.HandleFunc("POST /v1/settlements/batches", s.createBatch)
	if err := httpx.Serve(ctx, httpx.NewServer(":8098", httpx.Correlation(principal.Protect(httpx.WithPoolAndOutboxMetrics(mux, os.Getenv("METRICS_TOKEN"), db))))); err != nil {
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
	log.Fatal("settlements database is unavailable")
	return nil
}

func (s *service) health(w http.ResponseWriter, r *http.Request) {
	if dbx.Ping(r.Context(), s.db) != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	httpx.JSON(w, 200, map[string]string{"status": "ok"})
}

func (s *service) balances(w http.ResponseWriter, r *http.Request) {
	if !httpx.IsPlatformAdmin(r.Header.Get("X-Principal-Role")) {
		httpx.Error(w, 403, "administrator role is required")
		return
	}
	rows, err := s.db.Query(r.Context(),
		`SELECT seller_id,available_minor,pending_minor,currency FROM seller_balances ORDER BY seller_id`)
	if err != nil {
		httpx.Error(w, 500, "could not read balances")
		return
	}
	defer rows.Close()
	results := []balance{}
	for rows.Next() {
		var result balance
		if rows.Scan(&result.SellerID, &result.AvailableMinor, &result.PendingMinor, &result.Currency) != nil {
			httpx.Error(w, 500, "could not decode balance")
			return
		}
		results = append(results, result)
	}
	if err := rows.Err(); err != nil {
		httpx.Error(w, 500, "could not read balances")
		return
	}
	httpx.JSON(w, 200, map[string]any{"items": results, "count": len(results)})
}

// sellerEarnings shows the caller's own balances, recent ledger entries and
// upcoming releases.
func (s *service) sellerEarnings(w http.ResponseWriter, r *http.Request) {
	seller, err := sellerauth.Resolve(r.Context(), r.Header.Get("X-Customer-ID"))
	if errors.Is(err, sellerauth.ErrNotSeller) {
		httpx.Error(w, http.StatusForbidden, "approved seller account required")
		return
	}
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "seller resolution unavailable")
		return
	}
	balances := []balance{}
	rows, err := s.db.Query(r.Context(), `SELECT seller_id,available_minor,pending_minor,currency
		FROM seller_balances WHERE seller_id=$1 ORDER BY currency`, seller.ID)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read balances")
		return
	}
	for rows.Next() {
		var item balance
		if err := rows.Scan(&item.SellerID, &item.AvailableMinor, &item.PendingMinor, &item.Currency); err != nil {
			rows.Close()
			httpx.Error(w, http.StatusServiceUnavailable, "could not read balances")
			return
		}
		balances = append(balances, item)
	}
	rows.Close()
	type ledgerItem struct {
		Type        string    `json:"type"`
		AmountMinor int64     `json:"amountMinor"`
		Currency    string    `json:"currency"`
		Reference   string    `json:"reference"`
		CreatedAt   time.Time `json:"createdAt"`
	}
	ledger := []ledgerItem{}
	rows, err = s.db.Query(r.Context(), `SELECT entry_type,amount_minor,currency,reference_id,created_at
		FROM ledger_entries WHERE seller_id=$1 ORDER BY created_at DESC LIMIT 100`, seller.ID)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read ledger")
		return
	}
	for rows.Next() {
		var item ledgerItem
		if err := rows.Scan(&item.Type, &item.AmountMinor, &item.Currency, &item.Reference, &item.CreatedAt); err != nil {
			rows.Close()
			httpx.Error(w, http.StatusServiceUnavailable, "could not read ledger")
			return
		}
		ledger = append(ledger, item)
	}
	rows.Close()
	var nextRelease *time.Time
	_ = s.db.QueryRow(r.Context(), `SELECT min(release_at) FROM pending_releases WHERE seller_id=$1 AND released_at IS NULL`,
		seller.ID).Scan(&nextRelease)
	httpx.JSON(w, http.StatusOK, map[string]any{"sellerId": seller.ID, "balances": balances, "ledger": ledger, "nextReleaseAt": nextRelease})
}

type batchRequest struct {
	SellerID    string `json:"sellerId"`
	AmountMinor int64  `json:"amountMinor"`
	Currency    string `json:"currency"`
}

func (s *service) createBatch(w http.ResponseWriter, r *http.Request) {
	if !httpx.IsPlatformAdmin(r.Header.Get("X-Principal-Role")) {
		httpx.Error(w, 403, "administrator role is required")
		return
	}
	var req batchRequest
	if json.NewDecoder(r.Body).Decode(&req) != nil || req.SellerID == "" || req.AmountMinor <= 0 || len(req.Currency) != 3 {
		httpx.Error(w, 400, "seller, positive amount and currency are required")
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	currency := strings.ToUpper(req.Currency)
	reserved, err := tx.Exec(r.Context(),
		`UPDATE seller_balances SET available_minor=available_minor-$3,updated_at=now()
		 WHERE seller_id=$1 AND currency=$2 AND available_minor>=$3`,
		req.SellerID, currency, req.AmountMinor)
	if err != nil {
		httpx.Error(w, 500, "could not reserve payout")
		return
	}
	if reserved.RowsAffected() != 1 {
		httpx.Error(w, 409, "insufficient available balance")
		return
	}
	id := ids.New()
	if _, err = tx.Exec(r.Context(),
		`INSERT INTO payout_batches(id,seller_id,amount_minor,currency,status) VALUES($1,$2,$3,$4,'CREATED')`,
		id, req.SellerID, req.AmountMinor, currency); err != nil {
		httpx.Error(w, 500, "could not create payout batch")
		return
	}
	if _, err = tx.Exec(r.Context(),
		`INSERT INTO ledger_entries(id,seller_id,entry_type,amount_minor,currency,reference_id)
		 VALUES($1,$2,'PAYOUT',$3,$4,$5)`,
		ids.New(), req.SellerID, -req.AmountMinor, currency, id); err != nil {
		httpx.Error(w, 500, "could not record payout")
		return
	}
	event := contracts.NewEvent(r.Context(), contracts.SettlementCreated, "settlements", "payout", id,
		httpx.CorrelationID(r), "", contracts.SettlementData{
			BatchID: id, SellerID: req.SellerID, AmountMinor: req.AmountMinor,
			Currency: currency, Status: "CREATED",
		}, time.Now().UTC())
	payload, _ := json.Marshal(event)
	if _, err = tx.Exec(r.Context(),
		`INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)`,
		event.ID, "commerce.settlements.v1", event.Key, payload, event.OccurredAt); err != nil {
		httpx.Error(w, 500, "could not queue payout")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "could not commit payout batch")
		return
	}
	httpx.JSON(w, 201, map[string]string{"id": id, "status": "CREATED"})
}

func consume(ctx context.Context, s *service, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.commissions.v1", "settlements-commissions-v1",
		func(ctx context.Context, raw []byte) error {
			var envelope contracts.Event[json.RawMessage]
			if err := json.Unmarshal(raw, &envelope); err != nil {
				return err
			}
			switch envelope.Type {
			case contracts.CommissionCalculated:
				var event contracts.Event[contracts.CommissionData]
				if err := json.Unmarshal(raw, &event); err != nil {
					return err
				}
				return s.creditPending(ctx, event, holdPeriod())
			case contracts.CommissionReversed:
				var event contracts.Event[contracts.CommissionReversalData]
				if err := json.Unmarshal(raw, &event); err != nil {
					return err
				}
				return s.applyReversal(ctx, event)
			default:
				return nil
			}
		})
	if err != nil {
		log.Printf("settlements consumer stopped: %v", err)
	}
}

// holdPeriod is how long accrued seller earnings stay pending (covering the
// return/refund window) before they can be paid out.
func holdPeriod() time.Duration {
	days, err := strconv.Atoi(strings.TrimSpace(os.Getenv("SETTLEMENT_HOLD_DAYS")))
	if err != nil || days < 0 || days > 365 {
		days = 14
	}
	return time.Duration(days) * 24 * time.Hour
}

func claimEvent(ctx context.Context, tx pgx.Tx, eventID string) (bool, error) {
	tag, err := tx.Exec(ctx, `INSERT INTO processed_events(event_id) VALUES($1) ON CONFLICT DO NOTHING`, eventID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// creditPending books a paid order's seller payable as pending. It becomes
// available only after the hold period, so refunds in that window never pay
// out money the platform has to claw back.
func (s *service) creditPending(ctx context.Context, event contracts.Event[contracts.CommissionData], hold time.Duration) error {
	data := event.Data
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	fresh, err := claimEvent(ctx, tx, event.ID)
	if err != nil {
		return err
	}
	if !fresh {
		return tx.Commit(ctx)
	}
	credited, err := tx.Exec(ctx,
		`INSERT INTO ledger_entries(id,seller_id,entry_type,amount_minor,currency,reference_id)
		 VALUES($1,$2,'SALE_PAYABLE',$3,$4,$5) ON CONFLICT(reference_id,seller_id,entry_type) DO NOTHING`,
		ids.New(), data.SellerID, data.PayableMinor, data.Currency, data.EntryID)
	if err != nil {
		return err
	}
	if credited.RowsAffected() == 0 {
		return tx.Commit(ctx)
	}
	if _, err = tx.Exec(ctx,
		`INSERT INTO seller_balances(seller_id,available_minor,pending_minor,currency)
		 VALUES($1,0,$2,$3)
		 ON CONFLICT(seller_id,currency) DO UPDATE SET
		 pending_minor=seller_balances.pending_minor+EXCLUDED.pending_minor,
		 updated_at=now()`,
		data.SellerID, data.PayableMinor, data.Currency); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx,
		`INSERT INTO pending_releases(entry_id,seller_id,currency,amount_minor,release_at)
		 VALUES($1,$2,$3,$4,now()+($5::bigint * interval '1 second')) ON CONFLICT(entry_id) DO NOTHING`,
		data.EntryID, data.SellerID, data.Currency, data.PayableMinor, int64(hold/time.Second)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// applyReversal claws back payable after a refund: first from the entry's
// still-pending amount, then from available balance (which may go negative,
// meaning the seller owes the platform and payouts are blocked).
func (s *service) applyReversal(ctx context.Context, event contracts.Event[contracts.CommissionReversalData]) error {
	data := event.Data
	if data.ReversalID == "" || data.AmountMinor <= 0 {
		return nil
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	fresh, err := claimEvent(ctx, tx, event.ID)
	if err != nil {
		return err
	}
	if !fresh {
		return tx.Commit(ctx)
	}
	booked, err := tx.Exec(ctx,
		`INSERT INTO ledger_entries(id,seller_id,entry_type,amount_minor,currency,reference_id)
		 VALUES($1,$2,'REVERSAL',$3,$4,$5) ON CONFLICT(reference_id,seller_id,entry_type) DO NOTHING`,
		ids.New(), data.SellerID, -data.AmountMinor, data.Currency, data.ReversalID)
	if err != nil {
		return err
	}
	if booked.RowsAffected() == 0 {
		return tx.Commit(ctx)
	}
	var pendingRemaining int64
	err = tx.QueryRow(ctx, `SELECT amount_minor FROM pending_releases
		WHERE entry_id=$1 AND released_at IS NULL FOR UPDATE`, data.EntryID).Scan(&pendingRemaining)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	fromPending, fromAvailable := splitReversal(data.AmountMinor, pendingRemaining)
	if fromPending > 0 {
		if _, err := tx.Exec(ctx, `UPDATE pending_releases SET amount_minor=amount_minor-$2 WHERE entry_id=$1`,
			data.EntryID, fromPending); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO seller_balances(seller_id,available_minor,pending_minor,currency)
		 VALUES($1,-$3::bigint,-$2::bigint,$4)
		 ON CONFLICT(seller_id,currency) DO UPDATE SET
		 pending_minor=seller_balances.pending_minor-$2,
		 available_minor=seller_balances.available_minor-$3,
		 updated_at=now()`,
		data.SellerID, fromPending, fromAvailable, data.Currency); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// splitReversal takes a reversal first from the pending amount, then from
// available balance.
func splitReversal(amount, pendingRemaining int64) (fromPending, fromAvailable int64) {
	if pendingRemaining < 0 {
		pendingRemaining = 0
	}
	fromPending = amount
	if fromPending > pendingRemaining {
		fromPending = pendingRemaining
	}
	return fromPending, amount - fromPending
}

// releaseLoop moves pending earnings to available once their hold expires.
func (s *service) releaseLoop(ctx context.Context, _ time.Duration) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		for {
			released, err := s.releaseDue(ctx, 100)
			if err != nil {
				log.Printf("settlement release failed: %v", err)
				break
			}
			if released < 100 {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *service) releaseDue(ctx context.Context, limit int) (int, error) {
	batchCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	tx, err := s.db.Begin(batchCtx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(batchCtx)
	rows, err := tx.Query(batchCtx, `UPDATE pending_releases SET released_at=now()
		WHERE entry_id IN (SELECT entry_id FROM pending_releases
			WHERE released_at IS NULL AND release_at<=now()
			ORDER BY release_at LIMIT $1 FOR UPDATE SKIP LOCKED)
		RETURNING entry_id,seller_id,currency,amount_minor`, limit)
	if err != nil {
		return 0, err
	}
	type release struct {
		entryID, sellerID, currency string
		amount                      int64
	}
	releases := []release{}
	for rows.Next() {
		var item release
		if err := rows.Scan(&item.entryID, &item.sellerID, &item.currency, &item.amount); err != nil {
			rows.Close()
			return 0, err
		}
		releases = append(releases, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, item := range releases {
		if item.amount <= 0 {
			continue
		}
		if _, err := tx.Exec(batchCtx,
			`INSERT INTO ledger_entries(id,seller_id,entry_type,amount_minor,currency,reference_id)
			 VALUES($1,$2,'RELEASE',$3,$4,$5) ON CONFLICT(reference_id,seller_id,entry_type) DO NOTHING`,
			ids.New(), item.sellerID, item.amount, item.currency, item.entryID); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(batchCtx, `UPDATE seller_balances SET pending_minor=pending_minor-$3,
			available_minor=available_minor+$3,updated_at=now() WHERE seller_id=$1 AND currency=$2`,
			item.sellerID, item.currency, item.amount); err != nil {
			return 0, err
		}
	}
	return len(releases), tx.Commit(batchCtx)
}

func relay(ctx context.Context, db *pgxpool.Pool, brokers []string) {
	eventbus.RunOutboxRelay(ctx, db, brokers)
}
