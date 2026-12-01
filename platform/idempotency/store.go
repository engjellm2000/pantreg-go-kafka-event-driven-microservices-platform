package idempotency

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"

	"github.com/jackc/pgx/v5"
)

// Store is a test/local implementation. Production adapters persist these
// records atomically with the command result and expire them by policy.
type Store struct {
	mu     sync.Mutex
	values map[string]Result
}
type Result struct {
	RequestHash string
	Status      int
	Body        []byte
}

func NewStore() *Store        { return &Store{values: make(map[string]Result)} }
func Hash(body []byte) string { sum := sha256.Sum256(body); return hex.EncodeToString(sum[:]) }
func (s *Store) Get(key string) (Result, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.values[key]
	return v, ok
}
func (s *Store) Put(key string, value Result) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values[key] = value
}

// ReplayOrReserve atomically creates or loads a scoped idempotency record.
// A zero response status means the original request is still in progress.
func ReplayOrReserve(tx pgx.Tx, ctx context.Context, principalID, endpoint, key, requestHash string) (Result, bool, bool, bool, error) {
	tag, err := tx.Exec(ctx,
		`INSERT INTO idempotency_records(principal_id,endpoint,idempotency_key,request_hash,response_status,response_body)
		 VALUES($1,$2,$3,$4,0,NULL)
		 ON CONFLICT(principal_id,endpoint,idempotency_key) DO NOTHING`,
		principalID, endpoint, key, requestHash)
	if err != nil {
		return Result{}, false, false, false, err
	}
	if tag.RowsAffected() == 1 {
		return Result{RequestHash: requestHash, Status: 0}, false, false, false, nil
	}

	var result Result
	var status int
	err = tx.QueryRow(ctx,
		`SELECT request_hash,response_status,response_body
		   FROM idempotency_records
		  WHERE principal_id=$1 AND endpoint=$2 AND idempotency_key=$3
		  FOR UPDATE`,
		principalID, endpoint, key).Scan(&result.RequestHash, &status, &result.Body)
	if err != nil {
		return Result{}, false, false, false, err
	}
	result.Status = status
	if result.RequestHash != requestHash {
		return result, false, true, false, nil
	}
	if result.Status == 0 {
		return result, false, false, true, nil
	}
	return result, true, false, false, nil
}

// Queryer is satisfied by *pgxpool.Pool, *pgx.Conn and pgx.Tx.
type Queryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Lookup reads a completed record without locking, so a handler can answer a
// retried request before doing remote calls or opening a transaction. It
// reports found=false for unknown keys and for requests still in progress;
// callers must still go through ReplayOrReserve, which settles races.
func Lookup(ctx context.Context, db Queryer, principalID, endpoint, key string) (Result, bool, error) {
	var result Result
	err := db.QueryRow(ctx,
		`SELECT request_hash,response_status,response_body
		   FROM idempotency_records
		  WHERE principal_id=$1 AND endpoint=$2 AND idempotency_key=$3 AND response_status<>0`,
		principalID, endpoint, key).Scan(&result.RequestHash, &result.Status, &result.Body)
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{}, false, nil
	}
	if err != nil {
		return Result{}, false, err
	}
	return result, true, nil
}

func StoreResponse(tx pgx.Tx, ctx context.Context, principalID, endpoint, key string, status int, body []byte) error {
	_, err := tx.Exec(ctx,
		`UPDATE idempotency_records
		    SET response_status=$4,response_body=$5,updated_at=now()
		  WHERE principal_id=$1 AND endpoint=$2 AND idempotency_key=$3`,
		principalID, endpoint, key, status, body)
	return err
}
