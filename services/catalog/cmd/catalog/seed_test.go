package main

import (
	"strings"
	"testing"
)

// Consumers (search, pricing) treat ProductPublished as a full snapshot.
// Partial seed events used to be published last and erased brand names,
// images and tax categories from search; every seed event must use the
// shared full-snapshot function.
func TestDemoSeedPublishesFullProductSnapshots(t *testing.T) {
	events := strings.Count(demoCatalog, "'type','commerce.catalog.v1.ProductPublished'")
	snapshots := strings.Count(demoCatalog, "'data',demo_product_snapshot(p)")
	if events == 0 || events != snapshots {
		t.Fatalf("seed has %d ProductPublished events but %d use demo_product_snapshot", events, snapshots)
	}
	for _, field := range []string{"'brandName'", "'imageUrls'", "'taxCategory'", "'details'", "'description'"} {
		if !strings.Contains(demoCatalog, field) {
			t.Errorf("demo_product_snapshot is missing %s", field)
		}
	}
}
