//go:build integration

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/testdb"
)

func seedSearchProducts(t *testing.T, s *service) {
	t.Helper()
	products := []struct{ id, name, brand, category, merchant, merchantType string }{
		{"phone-a", "Phone A", "Apple", "Teknologji > Telefona > iPhone", "shopclass", "OWN"},
		{"phone-b", "Phone B", "Samsung", "Teknologji > Telefona > Android", "shopclass", "OWN"},
		{"tv-b", "TV B", "Samsung", "Teknologji > Audio & video > Televizorë", "partner-1", "PARTNER"},
		{"perfume-l", "Perfume L", "Lattafa", "Bukuri & kujdes > Parfume", "partner-2", "PARTNER"},
		{"no-brand", "Mug", "", "Shtëpi & kuzhinë > Kuzhinë", "partner-2", "PARTNER"},
	}
	for _, p := range products {
		if _, err := s.db.Exec(context.Background(), `INSERT INTO search_products
			(product_id,sku,name,brand_name,category,price_minor,currency,merchant_id,merchant_name,merchant_type,search_text,image_urls)
			VALUES($1,$1,$2,$3,$4,1000,'EUR',$5,$5,$6,$2,'[]'::jsonb)`,
			p.id, p.name, p.brand, p.category, p.merchant, p.merchantType); err != nil {
			t.Fatal(err)
		}
	}
}

func brandValues(f searchFacets) []string {
	values := []string{}
	for _, facet := range f.Brands {
		values = append(values, facet.Value)
	}
	return values
}

// Brand, seller and seller-type facets apply every active filter except
// their own; the category facet keeps counting across the whole query so the
// tree stays navigable. Before, every facet ignored the filters, so a brand
// list inside "Teknologji" offered perfume brands that led to empty results.
func TestFacetsAreScopedToOtherActiveFilters(t *testing.T) {
	s := &service{db: testdb.New(t, migrations, "migrations")}
	seedSearchProducts(t, s)
	ctx := context.Background()

	inTech, err := s.facets(ctx, searchOptions{category: "Teknologji"})
	if err != nil {
		t.Fatal(err)
	}
	if got := brandValues(inTech); !slices.Equal(got, []string{"Apple", "Samsung"}) {
		t.Fatalf("brands in Teknologji = %v, want [Apple Samsung]", got)
	}
	if len(inTech.Categories) != 5 {
		t.Fatalf("category facet should ignore the category filter, got %d values", len(inTech.Categories))
	}
	if len(inTech.Merchants) != 2 {
		t.Fatalf("sellers in Teknologji = %+v, want shopclass and partner-1", inTech.Merchants)
	}

	// Choosing a brand keeps the sibling brands of the category visible
	// (disjunctive), but narrows the other groups to that brand.
	apple, err := s.facets(ctx, searchOptions{category: "Teknologji", brandName: "Apple"})
	if err != nil {
		t.Fatal(err)
	}
	if got := brandValues(apple); !slices.Equal(got, []string{"Apple", "Samsung"}) {
		t.Fatalf("brands with Apple selected = %v, want [Apple Samsung]", got)
	}
	if len(apple.Merchants) != 1 || apple.Merchants[0].ID != "shopclass" {
		t.Fatalf("sellers with Apple selected = %+v, want only shopclass", apple.Merchants)
	}

	// A seller filter narrows the brand list to that seller's brands.
	partner, err := s.facets(ctx, searchOptions{merchantType: "PARTNER"})
	if err != nil {
		t.Fatal(err)
	}
	if got := brandValues(partner); !slices.Equal(got, []string{"Lattafa", "Samsung"}) {
		t.Fatalf("partner brands = %v, want [Lattafa Samsung] (empty brand omitted)", got)
	}
	if len(partner.MerchantType) != 2 {
		t.Fatalf("seller-type facet should ignore its own filter, got %+v", partner.MerchantType)
	}
}

// Search and suggestions return every field a product card shows straight
// from the index (no catalog lookups in the storefront), and a republish
// without a compare-at price clears it.
func TestIndexCarriesCardFields(t *testing.T) {
	s := &service{db: testdb.New(t, migrations, "migrations")}
	ctx := context.Background()
	compareAt, minDays, maxDays := int64(129900), 2, 4
	publish := func(eventID string, compare *int64) {
		t.Helper()
		event := contracts.NewEvent(ctx, contracts.ProductPublished, "catalog", "product", "tv-55",
			"4bf92f3577b34da6a3ce929d0e0e4736", "", contracts.ProductPublishedData{
				ProductID: "tv-55", SKU: "TV-55", Name: "Televizor 55 inç", BrandName: "Samsung",
				Category: "Teknologji > Audio & video > Televizorë", ImageURLs: []string{"https://cdn.example/tv.webp"},
				PriceMinor: 99900, CompareAtPriceMinor: compare, Currency: "EUR",
				EstimatedDeliveryMinBusinessDays: &minDays, EstimatedDeliveryMaxBusinessDays: &maxDays,
				MerchantID: "shopclass", MerchantName: "ShopClass", MerchantType: "OWN",
			}, time.Now())
		event.ID = eventID
		if err := s.indexPublished(ctx, event); err != nil {
			t.Fatal(err)
		}
	}
	type card struct {
		ImageURLs                        []string `json:"imageUrls"`
		CompareAtPriceMinor              *int64   `json:"compareAtPriceMinor"`
		EstimatedDeliveryMinBusinessDays *int     `json:"estimatedDeliveryMinBusinessDays"`
		EstimatedDeliveryMaxBusinessDays *int     `json:"estimatedDeliveryMaxBusinessDays"`
	}
	get := func(handler http.HandlerFunc, target string) card {
		t.Helper()
		recorder := httptest.NewRecorder()
		handler(recorder, httptest.NewRequest(http.MethodGet, target, nil))
		var body struct{ Items []card }
		if recorder.Code != http.StatusOK || json.Unmarshal(recorder.Body.Bytes(), &body) != nil || len(body.Items) != 1 {
			t.Fatalf("%s: status %d body %s", target, recorder.Code, recorder.Body.String())
		}
		return body.Items[0]
	}

	publish("evt-1", &compareAt)
	for _, got := range []card{get(s.search, "/v1/search?q=televizor"), get(s.suggestions, "/v1/search/suggestions?q=televizor")} {
		if len(got.ImageURLs) != 1 || got.CompareAtPriceMinor == nil || *got.CompareAtPriceMinor != compareAt ||
			got.EstimatedDeliveryMinBusinessDays == nil || *got.EstimatedDeliveryMinBusinessDays != 2 ||
			got.EstimatedDeliveryMaxBusinessDays == nil || *got.EstimatedDeliveryMaxBusinessDays != 4 {
			t.Fatalf("card fields missing: %+v", got)
		}
	}

	publish("evt-2", nil) // discount removed
	if got := get(s.search, "/v1/search?q=televizor"); got.CompareAtPriceMinor != nil {
		t.Fatalf("compare-at price kept after republish without it: %d", *got.CompareAtPriceMinor)
	}
}
