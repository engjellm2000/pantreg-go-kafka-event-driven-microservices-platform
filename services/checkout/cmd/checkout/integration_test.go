//go:build integration

package main

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/shopclass/commerce/platform/idempotency"
	"github.com/shopclass/commerce/platform/testdb"
)

// A double-clicked checkout: the duplicate request finds the quote already
// consumed by the original, whose transaction has not committed yet. It must
// wait for the original and replay its response, not answer 422. Seen in
// tests/race: 2 of 20 identical requests got "quote is unavailable".
func TestDuplicateCheckoutWithConsumedQuoteReplaysOriginal(t *testing.T) {
	a := &app{db: testdb.New(t, migrations, "migrations")}
	ctx := context.Background()
	const customer, key, hash = "customer-1", "key-1", "hash-1"

	original, err := a.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer original.Rollback(ctx)
	if _, _, _, _, err := idempotency.ReplayOrReserve(original, ctx, customer, "POST /v1/checkouts", key, hash); err != nil {
		t.Fatal(err)
	}

	done := make(chan *httptest.ResponseRecorder)
	go func() {
		recorder := httptest.NewRecorder()
		a.rejectUnusableQuote(recorder, httptest.NewRequest("POST", "/v1/checkouts", nil), customer, key, hash, "quote is invalid")
		done <- recorder
	}()

	// The duplicate must be waiting on the original, not answering yet.
	select {
	case recorder := <-done:
		t.Fatalf("duplicate answered %d before the original committed", recorder.Code)
	case <-time.After(300 * time.Millisecond):
	}

	body := []byte(`{"id":"checkout-1","status":"STARTED"}`)
	if err := idempotency.StoreResponse(original, ctx, customer, "POST /v1/checkouts", key, 202, body); err != nil {
		t.Fatal(err)
	}
	if err := original.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	select {
	case recorder := <-done:
		if recorder.Code != 202 || recorder.Body.String() != string(body) {
			t.Fatalf("duplicate got %d %q, want the original 202 response", recorder.Code, recorder.Body.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("duplicate did not answer after the original committed")
	}
}

// A request that owns its key and has an unusable quote gets 422, and its
// key reservation is not kept, so a retry with a fresh quote can go through.
func TestUnusableQuoteWithoutOriginalIs422AndFreesTheKey(t *testing.T) {
	a := &app{db: testdb.New(t, migrations, "migrations")}
	recorder := httptest.NewRecorder()
	a.rejectUnusableQuote(recorder, httptest.NewRequest("POST", "/v1/checkouts", nil), "customer-2", "key-2", "hash-2", "quote is unavailable or expired")
	if recorder.Code != 422 {
		t.Fatalf("got %d, want 422", recorder.Code)
	}
	var count int
	if err := a.db.QueryRow(context.Background(),
		"SELECT COUNT(*) FROM idempotency_records WHERE principal_id='customer-2' AND idempotency_key='key-2'").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("rejected request left %d idempotency record(s) behind", count)
	}
}
