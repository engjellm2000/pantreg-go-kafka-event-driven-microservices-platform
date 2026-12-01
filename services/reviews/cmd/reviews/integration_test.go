//go:build integration

package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/shopclass/commerce/platform/testdb"
)

// Listing pages show one rating per card from a single request; only
// approved reviews count, and products without reviews are omitted.
func TestSummaryAveragesOnlyApprovedReviews(t *testing.T) {
	s := &service{db: testdb.New(t, migrations, "migrations")}
	for i, review := range []struct {
		product, status string
		rating          int
	}{
		{"tv", "APPROVED", 5}, {"tv", "APPROVED", 4}, {"tv", "APPROVED", 4},
		{"tv", "PENDING", 1}, {"tv", "REJECTED", 1}, {"mug", "APPROVED", 3},
	} {
		if _, err := s.db.Exec(context.Background(),
			`INSERT INTO reviews(id,product_id,customer_id,rating,body,status) VALUES($1,$2,$3,$4,'ok',$5)`,
			"r"+string(rune('a'+i)), review.product, "c"+string(rune('a'+i)), review.rating, review.status); err != nil {
			t.Fatal(err)
		}
	}
	recorder := httptest.NewRecorder()
	s.summary(recorder, httptest.NewRequest("GET", "/v1/reviews/summary?productIds=tv,mug,unknown", nil))
	var body struct{ Items []ratingSummary }
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil || recorder.Code != 200 {
		t.Fatalf("%d %s", recorder.Code, recorder.Body.String())
	}
	if len(body.Items) != 2 {
		t.Fatalf("items = %+v, want mug and tv only", body.Items)
	}
	if mug, tv := body.Items[0], body.Items[1]; mug.ProductID != "mug" || mug.Count != 1 || tv.Average != 4.3 || tv.Count != 3 {
		t.Fatalf("got %+v, want mug 3.0/1 and tv 4.3/3", body.Items)
	}
}

// A purchase becomes reviewable only once its order is delivered, whichever
// of OrderPlaced / OrderDelivered arrives first. Before, OrderPlaced alone
// made it "verified", so a cancelled order's customer could review.
func TestPurchaseIsReviewableOnlyAfterDelivery(t *testing.T) {
	s := &service{db: testdb.New(t, migrations, "migrations")}
	ctx := context.Background()
	verified := func(customer, product string) bool {
		var ok bool
		if err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM verified_purchases WHERE customer_id=$1 AND product_id=$2)`,
			customer, product).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}

	// Placed, never delivered (for example cancelled): not reviewable.
	if err := s.recordOrderPlaced(ctx, "e1", "o1", "alice", []string{"tv"}); err != nil {
		t.Fatal(err)
	}
	if verified("alice", "tv") {
		t.Fatal("placed order made the product reviewable before delivery")
	}
	// Delivered: both lines of the order become reviewable.
	if err := s.recordOrderPlaced(ctx, "e2", "o2", "alice", []string{"tv", "buds"}); err != nil {
		t.Fatal(err)
	}
	if err := s.recordOrderDelivered(ctx, "e3", "o2", "alice"); err != nil {
		t.Fatal(err)
	}
	if !verified("alice", "tv") || !verified("alice", "buds") {
		t.Fatal("delivered order did not make its products reviewable")
	}
	// Delivery event processed before the placement event (different topics).
	if err := s.recordOrderDelivered(ctx, "e4", "o3", "bob"); err != nil {
		t.Fatal(err)
	}
	if verified("bob", "mug") {
		t.Fatal("reviewable before the order's lines were known")
	}
	if err := s.recordOrderPlaced(ctx, "e5", "o3", "bob", []string{"mug"}); err != nil {
		t.Fatal(err)
	}
	if !verified("bob", "mug") {
		t.Fatal("late OrderPlaced did not complete the delivered purchase")
	}
	// Redelivered events are ignored.
	if err := s.recordOrderDelivered(ctx, "e3", "o2", "alice"); err != nil {
		t.Fatal(err)
	}
}
