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
