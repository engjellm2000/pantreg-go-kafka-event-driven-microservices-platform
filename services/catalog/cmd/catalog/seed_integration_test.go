//go:build integration

package main

import (
	"context"
	"strings"
	"testing"

	"github.com/shopclass/commerce/platform/testdb"
)

// The seed sends every published product as a ProductPublished snapshot whose
// event ID carries a hash of that snapshot: running an unchanged seed again
// sends nothing new, and a product whose seed data changed is sent once more,
// so search and pricing stop showing the old data.
func TestSeedResendsChangedProducts(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t, migrations, "migrations")
	apply := func(seed string) {
		t.Helper()
		if _, err := db.Exec(ctx, seed); err != nil {
			t.Fatal(err)
		}
	}
	published := func(productID string) (count int, lastMerchant string) {
		t.Helper()
		if err := db.QueryRow(ctx, `SELECT count(*),
				COALESCE((array_agg(payload->'data'->>'merchantName' ORDER BY occurred_at DESC, id DESC))[1], '')
			FROM outbox WHERE payload->>'type'='commerce.catalog.v1.ProductPublished'
			AND ($1='' OR event_key=$1)`, productID).Scan(&count, &lastMerchant); err != nil {
			t.Fatal(err)
		}
		return count, lastMerchant
	}

	apply(demoCatalog)
	total, _ := published("")
	khamrah, _ := published("lattafa-khamrah")

	apply(demoCatalog)
	if again, _ := published(""); again != total {
		t.Fatalf("an unchanged seed sent %d new ProductPublished events", again-total)
	}

	const row = "('lattafa-khamrah','LAT-KHAMRAH-75805','Khamrah',3990,'EUR','lattafa','Lattafa',"
	if strings.Count(demoCatalog, row) != 1 {
		t.Fatalf("seed row for lattafa-khamrah not found once")
	}
	apply(strings.Replace(demoCatalog, row, "('lattafa-khamrah','LAT-KHAMRAH-75805','Khamrah',3990,'EUR','lattafa','Lattafa Perfumes',", 1))
	if after, _ := published(""); after != total+1 {
		t.Fatalf("a seed with one changed product sent %d new events, want 1", after-total)
	}
	if count, merchant := published("lattafa-khamrah"); count != khamrah+1 || merchant != "Lattafa Perfumes" {
		t.Fatalf("lattafa-khamrah: %d events (was %d), latest merchant %q", count, khamrah, merchant)
	}
}
