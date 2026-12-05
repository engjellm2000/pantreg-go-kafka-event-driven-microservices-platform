package main

import (
	"encoding/base64"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSearchCursorRoundTrip(t *testing.T) {
	options := searchOptions{query: "kufje", sort: "relevance"}
	original := searchCursor{
		Version: 1, Scope: searchCursorScope(options), Sort: options.sort, ProductID: "product-48",
		RelevanceStage: 1, TextRank: 0.75, SimilarityRank: 0.9, UpdatedAt: time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC),
	}
	encoded, err := encodeSearchCursor(original)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := parseSearchCursor(encoded, options)
	if err != nil || parsed == nil || *parsed != original {
		t.Fatalf("parseSearchCursor() = %#v, %v; want %#v", parsed, err, original)
	}
}

func TestSearchCursorRejectsInvalidOrOutOfRange(t *testing.T) {
	options := searchOptions{sort: "newest"}
	if _, err := parseSearchCursor("not-base64", options); err == nil {
		t.Fatal("invalid base64 cursor was accepted")
	}
	legacyCursor := base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(maxSearchOffset + 1)))
	if _, err := parseSearchCursor(legacyCursor, options); err == nil {
		t.Fatal("out-of-range cursor was accepted")
	}
	valid := searchCursor{Version: 1, Scope: "wrong-scope", Sort: options.sort, ProductID: "product-1", UpdatedAt: time.Now()}
	encoded, err := encodeSearchCursor(valid)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseSearchCursor(encoded, options); err == nil {
		t.Fatal("cursor for a different search scope was accepted")
	}

	brandOptions := searchOptions{sort: "newest", brandName: "Apple"}
	brandCursor := searchCursor{
		Version: 1, Scope: searchCursorScope(brandOptions), Sort: brandOptions.sort,
		ProductID: "product-1", UpdatedAt: time.Now(),
	}
	encoded, err = encodeSearchCursor(brandCursor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseSearchCursor(encoded, searchOptions{sort: "newest", brandName: "Samsung"}); err == nil {
		t.Fatal("cursor for a different brand filter was accepted")
	}
}

func TestSearchCursorSupportsLegacyOffset(t *testing.T) {
	legacyCursor := base64.RawURLEncoding.EncodeToString([]byte("48"))
	parsed, err := parseSearchCursor(legacyCursor, searchOptions{sort: "relevance"})
	if err != nil || parsed == nil || !parsed.Legacy || parsed.LegacyOffset != 48 {
		t.Fatalf("parseSearchCursor() = %#v, %v; want legacy offset 48", parsed, err)
	}
}

func TestSearchCursorKeysetPredicates(t *testing.T) {
	cursor := searchCursor{
		ProductID: "product-1", PriceMinor: 1250,
		UpdatedAt: time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC),
	}
	tests := []struct {
		sort     string
		query    string
		wantSQL  string
		wantArgs int
	}{
		{"newest", "", "(updated_at < $1) OR (updated_at = $1 AND product_id > $2)", 2},
		{"price-asc", "", "(price_minor > $1) OR (price_minor = $1 AND product_id > $2)", 2},
		{"price-desc", "", "(price_minor < $1) OR (price_minor = $1 AND product_id > $2)", 2},
		{"name-asc", "", "(normalized_name > $1) OR (normalized_name = $1 AND product_id > $2)", 2},
		{"discount", "", "(discount_bps < $1) OR (discount_bps = $1 AND product_id > $2)", 2},
		{"relevance", "kufje", "relevance_stage = $1 AND text_rank = $2 AND similarity_rank = $3 AND updated_at = $4 AND product_id > $5", 5},
	}
	for _, test := range tests {
		t.Run(test.sort, func(t *testing.T) {
			options := searchOptions{sort: test.sort, query: test.query}
			cursor.Scope = searchCursorScope(options)
			cursor.Sort = options.sort
			cursor.Name = "kufje"
			cursor.RelevanceStage = 1
			cursor.TextRank = 0.75
			cursor.SimilarityRank = 0.9
			got, args := buildSearchCursorWhere(&cursor, options, nil)
			if !strings.Contains(got, test.wantSQL) {
				t.Fatalf("buildSearchCursorWhere() = %q, want it to contain %q", got, test.wantSQL)
			}
			if len(args) != test.wantArgs {
				t.Fatalf("buildSearchCursorWhere() args = %d, want %d", len(args), test.wantArgs)
			}
		})
	}
}

func TestParseSearchOptions(t *testing.T) {
	options, err := parseSearchOptions(url.Values{
		"q":            {"  kufje pa tela  "},
		"category":     {"Teknologji"},
		"brand":        {"Apple"},
		"merchant":     {"shop-1"},
		"merchantType": {"partner"},
		"currency":     {"eur"},
		"minPrice":     {"1200"},
		"maxPrice":     {"8000"},
		"sort":         {"price-asc"},
		"limit":        {"12"},
		"offset":       {"24"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if options.query != "kufje pa tela" || options.category != "Teknologji" || options.brandName != "Apple" ||
		options.merchantID != "shop-1" || options.merchantType != "PARTNER" ||
		options.currency != "EUR" || options.sort != "price-asc" ||
		options.limit != 12 || options.offset != 24 ||
		options.minPrice == nil || *options.minPrice != 1200 ||
		options.maxPrice == nil || *options.maxPrice != 8000 {
		t.Fatalf("unexpected parsed options: %#v", options)
	}

	where, args, queryArg, patternArg, tsqueryArg := buildSearchWhere(options, false)
	if !strings.Contains(where, "search_vector @@ to_tsquery('simple',$3)") ||
		!strings.Contains(where, "$1 <% search_folded") ||
		strings.Contains(where, "word_similarity($1,search_folded) >= 0.3") ||
		!strings.Contains(where, "category=$4") ||
		!strings.Contains(where, "lower(brand_name)=lower($5)") ||
		!strings.Contains(where, "merchant_id=$6") ||
		!strings.Contains(where, "merchant_type=$7") ||
		!strings.Contains(where, "currency=$8") ||
		!strings.Contains(where, "price_minor >= $9") ||
		!strings.Contains(where, "price_minor <= $10") ||
		!strings.Contains(where, `OR (search_folded LIKE '%' || $11 || '%' ESCAPE '\' OR search_folded LIKE '%' || $12 || '%' ESCAPE '\')`) {
		t.Fatalf("unexpected search conditions: %s", where)
	}
	if queryArg != 1 || patternArg != 2 || tsqueryArg != 3 || len(args) != 12 ||
		args[0] != "kufje pa tela" || args[4] != "Apple" ||
		args[2] != "(kufje:* | headphones:* | earbuds:* | earphones:* | degjuese:*) & (pa:*) & (tela:*)" ||
		args[10] != "kufje" || args[11] != "tela" {
		t.Fatalf("unexpected query parameters: query=%d pattern=%d tsquery=%d args=%#v", queryArg, patternArg, tsqueryArg, args)
	}
	options.relaxed = true
	if where, _, _, _, _ := buildSearchWhere(options, false); !strings.Contains(where, "word_similarity($1,search_folded) >= 0.3") {
		t.Fatalf("a relaxed search should accept similar text: %s", where)
	}
}

func TestSearchTokenConditionsMatchUsefulTermsOnly(t *testing.T) {
	condition, args := searchTokenConditions("gaming laptop pa gaming", 4)
	if condition != `(search_folded LIKE '%' || $4 || '%' ESCAPE '\' OR search_folded LIKE '%' || $5 || '%' ESCAPE '\')` {
		t.Fatalf("unexpected token condition: %s", condition)
	}
	if len(args) != 2 || args[0] != "gaming" || args[1] != "laptop" {
		t.Fatalf("unexpected token args: %#v", args)
	}

	condition, args = searchTokenConditions("tv pa", 1)
	if condition != "" || len(args) != 0 {
		t.Fatalf("short search tokens should not broaden results: condition=%q args=%#v", condition, args)
	}
}

func TestBuildSearchWhereMatchesCategoryDescendants(t *testing.T) {
	where, args, _, _, _ := buildSearchWhere(searchOptions{
		category: "Teknologji > Kompjuterë",
	}, false)

	if !strings.Contains(where, `(category=$1 OR starts_with(category,$1 || ' > '))`) {
		t.Fatalf("category filter should include descendants: %s", where)
	}
	if len(args) != 1 || args[0] != "Teknologji > Kompjuterë" {
		t.Fatalf("unexpected category filter args: %#v", args)
	}
}

func TestParseSearchOptionsRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name   string
		values url.Values
	}{
		{name: "limit", values: url.Values{"limit": {"101"}}},
		{name: "offset", values: url.Values{"offset": {"1000001"}}},
		{name: "sort", values: url.Values{"sort": {"random"}}},
		{name: "merchant type", values: url.Values{"merchantType": {"unknown"}}},
		{name: "currency", values: url.Values{"currency": {"eu"}}},
		{name: "brand length", values: url.Values{"brand": {strings.Repeat("x", 121)}}},
		{name: "price range", values: url.Values{"minPrice": {"20"}, "maxPrice": {"10"}}},
		{name: "price without currency", values: url.Values{"minPrice": {"20"}}},
		{name: "price sorting without currency", values: url.Values{"sort": {"price-asc"}}},
		{name: "query length", values: url.Values{"q": {strings.Repeat("x", 121)}}},
		{name: "on sale", values: url.Values{"onSale": {"yes"}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := parseSearchOptions(test.values); err == nil {
				t.Fatal("expected invalid search parameters to be rejected")
			}
		})
	}
}

func TestParseSearchMetadata(t *testing.T) {
	tests := []struct {
		name    string
		values  url.Values
		want    bool
		wantErr bool
	}{
		{name: "default includes metadata", values: url.Values{}, want: true},
		{name: "explicitly includes metadata", values: url.Values{"includeMetadata": {"true"}}, want: true},
		{name: "skips metadata", values: url.Values{"includeMetadata": {"false"}}, want: false},
		{name: "rejects invalid value", values: url.Values{"includeMetadata": {"sometimes"}}, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := parseSearchMetadata(test.values)
			if (err != nil) != test.wantErr || got != test.want {
				t.Fatalf("parseSearchMetadata() = %t, %v; want %t, error=%t", got, err, test.want, test.wantErr)
			}
		})
	}
}

func TestEscapeLike(t *testing.T) {
	if got, want := escapeLike(`wireless_50%\case`), `wireless\_50\%\\case`; got != want {
		t.Fatalf("escapeLike() = %q, want %q", got, want)
	}
}

func TestSearchOrder(t *testing.T) {
	options := searchOptions{query: "kufje", sort: "relevance"}
	if got := searchOrder(options); !strings.Contains(got, "text_rank") ||
		!strings.Contains(got, "similarity_rank") || !strings.Contains(got, "relevance_stage") {
		t.Fatalf("relevance ordering lacks ranking stages: %s", got)
	}
	options.sort = "price-desc"
	if got, want := searchOrder(options), "price_minor DESC, product_id ASC"; got != want {
		t.Fatalf("searchOrder() = %q, want %q", got, want)
	}
}

func TestOnSaleFilterAndDiscountSort(t *testing.T) {
	options, err := parseSearchOptions(url.Values{"onSale": {"1"}, "sort": {"discount"}})
	if err != nil || !options.onSale || options.sort != "discount" {
		t.Fatalf("parseSearchOptions() = %+v, %v; want onSale and discount sort", options, err)
	}
	// The on-offer condition applies even to the query-only scope the category
	// facet uses, so the offers page lists only categories with offers.
	for _, queryOnly := range []bool{false, true} {
		where, args, _, _, _ := buildSearchWhere(searchOptions{onSale: true, category: "Teknologji"}, queryOnly)
		if !strings.Contains(where, onSaleCondition) {
			t.Fatalf("buildSearchWhere(queryOnly=%v) = %q, want the on-offer condition", queryOnly, where)
		}
		if queryOnly && len(args) != 0 {
			t.Fatalf("query-only scope should ignore the category, got args %v", args)
		}
	}
	if got := searchOrder(searchOptions{sort: "discount"}); got != "discount_bps DESC, product_id ASC" {
		t.Fatalf("searchOrder(discount) = %q", got)
	}
	if searchCursorScope(searchOptions{onSale: true}) == searchCursorScope(searchOptions{}) {
		t.Fatal("a cursor from the offers list must not be valid for the full list")
	}
}
