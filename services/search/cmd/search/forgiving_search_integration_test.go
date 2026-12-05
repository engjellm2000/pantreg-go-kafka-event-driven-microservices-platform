//go:build integration

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sort"
	"testing"

	"github.com/shopclass/commerce/platform/testdb"
)

// Typos, missing accents, synonyms and word beginnings still find products;
// a query that matches nothing as typed falls back to close matches.
func TestSearchForgivesTyposAccentsAndSynonyms(t *testing.T) {
	s := &service{db: testdb.New(t, migrations, "migrations")}
	ctx := context.Background()
	for _, p := range []struct{ id, text string }{
		{"iphone", "iPhone 17 Apple Teknologji > Telefona"},
		{"shoes", "Këpucë vrapimi Nike Sport"},
		{"phone", "Galaxy telefon Samsung Teknologji > Telefona"},
		{"fryer", "Fritezë me ajër Braun Shtëpi & kuzhinë"},
	} {
		if _, err := s.db.Exec(ctx, `INSERT INTO search_products
			(product_id,sku,name,brand_name,category,price_minor,currency,merchant_id,merchant_name,merchant_type,search_text,image_urls)
			VALUES($1,$1,$2,'','Test',1000,'EUR','m','m','OWN',$2,'[]'::jsonb)`, p.id, p.text); err != nil {
			t.Fatal(err)
		}
	}
	type response struct {
		Items          []struct{ ID string }
		CorrectedQuery string
		Relaxed        bool
		Total          int64
	}
	search := func(path, query string) response {
		t.Helper()
		recorder := httptest.NewRecorder()
		handler := s.search
		if path == "suggestions" {
			handler = s.suggestions
		}
		handler(recorder, httptest.NewRequest(http.MethodGet, "/v1/search/"+path+"?includeMetadata=true&q="+url.QueryEscape(query), nil))
		var body response
		if recorder.Code != http.StatusOK || json.Unmarshal(recorder.Body.Bytes(), &body) != nil {
			t.Fatalf("%s %q: status %d body %s", path, query, recorder.Code, recorder.Body.String())
		}
		return body
	}
	ids := func(body response) []string {
		found := []string{}
		for _, item := range body.Items {
			found = append(found, item.ID)
		}
		sort.Strings(found)
		return found
	}

	for _, c := range []struct {
		query, corrected string
		want             []string
	}{
		{"iphnoe", "iphone", []string{"iphone"}},      // swapped letters, corrected
		{"kepuce", "", []string{"shoes"}},             // no accents typed
		{"FRITEZE BRAUN", "", []string{"fryer"}},      // case and accents
		{"handy", "", []string{"iphone", "phone"}},    // synonym of "telefon" (the iPhone is in "Telefona")
		{"galax", "", []string{"phone"}},              // start of a word
		{"telefona", "", []string{"iphone", "phone"}}, // category word
	} {
		body := search("", c.query)
		if got := ids(body); !slices.Equal(got, c.want) || body.CorrectedQuery != c.corrected || body.Relaxed {
			t.Errorf("search %q = %v corrected %q relaxed %v; want %v corrected %q", c.query, got, body.CorrectedQuery, body.Relaxed, c.want, c.corrected)
		}
		if got := ids(search("suggestions", c.query)); !slices.Equal(got, c.want) {
			t.Errorf("suggestions %q = %v, want %v", c.query, got, c.want)
		}
	}

	// Too far off to correct and no direct match, but similar text exists: the
	// search relaxes. (Several words already match on any one of them.)
	relaxed := search("", "fritzaaaa")
	if !relaxed.Relaxed || !slices.Equal(ids(relaxed), []string{"fryer"}) || relaxed.Total != 1 {
		t.Errorf("relaxed search = %v relaxed %v total %d, want [fryer] relaxed", ids(relaxed), relaxed.Relaxed, relaxed.Total)
	}
	if empty := search("", "qqqqzzzzxxxx"); len(empty.Items) != 0 {
		t.Errorf("an unrelated query should still find nothing, got %v", ids(empty))
	}
}
