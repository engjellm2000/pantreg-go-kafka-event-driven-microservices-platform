package main

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCatalogCursorRoundTrip(t *testing.T) {
	createdAt := time.Date(2026, 11, 26, 20, 0, 0, 123456789, time.FixedZone("test", 3600))
	cursor := encodeCatalogCursor(createdAt, "product-123")
	parsed, err := parseCatalogCursor(cursor)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.ID != "product-123" || !parsed.CreatedAt.Equal(createdAt) {
		t.Fatalf("parsed cursor = %+v, want product-123 at %s", parsed, createdAt)
	}
}

func TestCatalogCursorRejectsInvalidPayload(t *testing.T) {
	if _, err := parseCatalogCursor("not-base64"); err == nil {
		t.Fatal("invalid base64 cursor was accepted")
	}
	cursor := encodeCatalogCursor(time.Now().UTC(), "")
	if _, err := parseCatalogCursor(cursor); err == nil {
		t.Fatal("cursor with empty product ID was accepted")
	}
}

func TestQueryInt(t *testing.T) {
	tests := []struct {
		query    string
		name     string
		fallback int
		want     int
		wantErr  bool
	}{
		{query: "", name: "limit", fallback: 24, want: 24},
		{query: "?limit=12", name: "limit", fallback: 24, want: 12},
		{query: "?offset=-1", name: "offset", fallback: 0, want: -1},
		{query: "?limit=bad", name: "limit", wantErr: true},
	}
	for _, test := range tests {
		request := httptest.NewRequest("GET", "/v1/products"+test.query, nil)
		got, err := queryInt(request, test.name, test.fallback)
		if (err != nil) != test.wantErr || (!test.wantErr && got != test.want) {
			t.Errorf("queryInt(%q) = %d, %v; want %d, error=%v", test.query, got, err, test.want, test.wantErr)
		}
	}
}

func TestParseSellerListingPage(t *testing.T) {
	createdAt := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	cursor := encodeCatalogCursor(createdAt, "product-123")
	tests := []struct {
		name       string
		query      string
		wantLimit  int
		wantCursor bool
		wantErr    bool
	}{
		{name: "default limit", wantLimit: defaultSellerPageSize},
		{name: "custom limit and cursor", query: "?limit=80&cursor=" + cursor, wantLimit: 80, wantCursor: true},
		{name: "limit below range", query: "?limit=0", wantErr: true},
		{name: "limit above range", query: "?limit=101", wantErr: true},
		{name: "invalid cursor", query: "?cursor=not-base64", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest("GET", "/v1/seller/products"+test.query, nil)
			limit, parsedCursor, err := parseSellerListingPage(request)
			if (err != nil) != test.wantErr {
				t.Fatalf("parseSellerListingPage() error = %v, wantErr %v", err, test.wantErr)
			}
			if test.wantErr {
				return
			}
			if limit != test.wantLimit {
				t.Errorf("limit = %d, want %d", limit, test.wantLimit)
			}
			if (parsedCursor != nil) != test.wantCursor {
				t.Fatalf("cursor present = %v, want %v", parsedCursor != nil, test.wantCursor)
			}
			if parsedCursor != nil && (parsedCursor.ID != "product-123" || !parsedCursor.CreatedAt.Equal(createdAt)) {
				t.Errorf("parsed cursor = %+v, want product-123 at %s", parsedCursor, createdAt)
			}
		})
	}
}

func TestDecodeListingRequestRejectsOversizedBody(t *testing.T) {
	body := `{"sku":"` + strings.Repeat("x", maxListingRequestBytes) + `"}`
	request := httptest.NewRequest("POST", "/v1/products", strings.NewReader(body))
	response := httptest.NewRecorder()
	if _, ok := decodeListingRequest(response, request); ok {
		t.Fatal("oversized listing request was accepted")
	}
	if response.Code != 413 {
		t.Fatalf("status = %d, want 413", response.Code)
	}
}

func TestEditRejectsOversizedRequestBeforeSellerLookup(t *testing.T) {
	body := `{"sku":"` + strings.Repeat("x", maxListingRequestBytes) + `"}`
	request := httptest.NewRequest("PUT", "/v1/products/product-1", strings.NewReader(body))
	response := httptest.NewRecorder()
	(&catalog{}).edit(response, request)
	if response.Code != 413 {
		t.Fatalf("status = %d, want 413", response.Code)
	}
}

func TestValidListingRequestEnforcesFieldLimits(t *testing.T) {
	valid := listingRequest{
		SKU: strings.Repeat("s", maxListingSKUChars), Name: strings.Repeat("n", maxListingNameChars),
		BrandName: strings.Repeat("b", maxListingBrandChars), Description: strings.Repeat("d", maxListingDescription),
		PriceMinor: 0, Currency: "EUR", Category: strings.Repeat("c", maxListingCategoryChars),
	}

	if !validListingRequest(valid) {
		t.Fatal("valid listing at field limits was rejected")
	}
	comparisonPrice := int64(120)
	validOffer := valid
	validOffer.PriceMinor = 100
	validOffer.CompareAtPriceMinor = &comparisonPrice
	if !validListingRequest(validOffer) {
		t.Fatal("valid offer with a higher comparison price was rejected")
	}
	minDeliveryDays, maxDeliveryDays := 2, 5
	validDeliveryEstimate := valid
	validDeliveryEstimate.EstimatedDeliveryMinBusinessDays = &minDeliveryDays
	validDeliveryEstimate.EstimatedDeliveryMaxBusinessDays = &maxDeliveryDays
	if !validListingRequest(validDeliveryEstimate) {
		t.Fatal("valid estimated delivery window was rejected")
	}
	lowerComparisonPrice := int64(99)
	equalComparisonPrice := int64(100)
	oneDeliveryDay := 1
	tooManyDeliveryDays := maxEstimatedDeliveryBusinessDays + 1

	tests := []struct {
		name string
		edit func(*listingRequest)
	}{
		{name: "sku", edit: func(q *listingRequest) { q.SKU += "s" }},
		{name: "name", edit: func(q *listingRequest) { q.Name += "n" }},
		{name: "brand", edit: func(q *listingRequest) { q.BrandName += "b" }},
		{name: "description", edit: func(q *listingRequest) { q.Description += "d" }},
		{name: "category", edit: func(q *listingRequest) { q.Category += "c" }},
		{name: "negative price", edit: func(q *listingRequest) { q.PriceMinor = -1 }},
		{name: "comparison price below current price", edit: func(q *listingRequest) {
			q.PriceMinor = 100
			q.CompareAtPriceMinor = &lowerComparisonPrice
		}},
		{name: "comparison price equals current price", edit: func(q *listingRequest) {
			q.PriceMinor = 100
			q.CompareAtPriceMinor = &equalComparisonPrice
		}},
		{name: "currency", edit: func(q *listingRequest) { q.Currency = "EURO" }},
		{name: "delivery minimum without maximum", edit: func(q *listingRequest) {
			q.EstimatedDeliveryMinBusinessDays = &oneDeliveryDay
		}},
		{name: "delivery maximum without minimum", edit: func(q *listingRequest) {
			q.EstimatedDeliveryMaxBusinessDays = &oneDeliveryDay
		}},
		{name: "delivery minimum below one", edit: func(q *listingRequest) {
			zero := 0
			q.EstimatedDeliveryMinBusinessDays = &zero
			q.EstimatedDeliveryMaxBusinessDays = &oneDeliveryDay
		}},
		{name: "delivery minimum exceeds maximum", edit: func(q *listingRequest) {
			q.EstimatedDeliveryMinBusinessDays = &maxDeliveryDays
			q.EstimatedDeliveryMaxBusinessDays = &minDeliveryDays
		}},
		{name: "delivery maximum exceeds limit", edit: func(q *listingRequest) {
			q.EstimatedDeliveryMinBusinessDays = &oneDeliveryDay
			q.EstimatedDeliveryMaxBusinessDays = &tooManyDeliveryDays
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			candidate := valid
			test.edit(&candidate)
			if validListingRequest(candidate) {
				t.Fatal("invalid listing was accepted")
			}
		})
	}
}

func TestValidHomepageConfiguration(t *testing.T) {
	config := homepageConfiguration{Sections: []homepageSection{{
		ID: "featured-products", Type: "product_collection", Enabled: true,
		Title: "Zgjedhjet tona", Description: "Përzgjedhje e produkteve.",
		ProductIDs: []string{"product-1"}, Categories: []string{},
		CTA: homepageCTA{Label: "Shfleto", Href: "/search"},
	}}}
	if !validHomepageConfiguration(config) {
		t.Fatal("valid homepage configuration was rejected")
	}

	tests := []struct {
		name   string
		change func(*homepageConfiguration)
	}{
		{name: "blank section title", change: func(config *homepageConfiguration) {
			config.Sections[0].Title = "   "
		}},
		{name: "duplicate section IDs", change: func(config *homepageConfiguration) {
			config.Sections = append(config.Sections, config.Sections[0])
		}},
		{name: "external CTA", change: func(config *homepageConfiguration) {
			config.Sections[0].CTA.Href = "https://example.com"
		}},
		{name: "no visible sections", change: func(config *homepageConfiguration) {
			config.Sections[0].Enabled = false
		}},
		{name: "unknown section type", change: func(config *homepageConfiguration) {
			config.Sections[0].Type = "raw_html"
		}},
		{name: "too many curated products", change: func(config *homepageConfiguration) {
			config.Sections[0].ProductIDs = []string{
				"p1", "p2", "p3", "p4", "p5", "p6", "p7", "p8", "p9",
			}
		}},
		{name: "blank item title", change: func(config *homepageConfiguration) {
			config.Sections[0].Items = []homepageItem{{Title: "  "}}
		}},
		{name: "too many section items", change: func(config *homepageConfiguration) {
			config.Sections[0].Items = make([]homepageItem, maxHomepageItems+1)
			for index := range config.Sections[0].Items {
				config.Sections[0].Items[index].Title = "Item"
			}
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			invalid := config
			invalid.Sections = append([]homepageSection(nil), config.Sections...)
			test.change(&invalid)
			if validHomepageConfiguration(invalid) {
				t.Fatal("invalid homepage configuration was accepted")
			}
		})
	}
}

func TestDecodeHomepageRequestRejectsUnknownFieldsAndOversizedBody(t *testing.T) {
	tests := []struct {
		name string
		body string
		want int
	}{
		{
			name: "unknown field",
			body: `{"sections":[{"id":"hero","type":"hero","enabled":true,"title":"Titull","description":"","unexpected":true}]}`,
			want: 400,
		},
		{
			name: "oversized body",
			body: `{"sections":[{"id":"` + strings.Repeat("x", maxHomepageRequestBytes) + `"}]}`,
			want: 413,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest("PUT", "/v1/admin/homepage/draft", strings.NewReader(test.body))
			response := httptest.NewRecorder()
			if _, ok := decodeHomepageRequest(response, request); ok {
				t.Fatal("invalid homepage request was accepted")
			}
			if response.Code != test.want {
				t.Fatalf("status = %d, want %d", response.Code, test.want)
			}
		})
	}
}

func TestHomepageAdminEndpointsRequireAdministrator(t *testing.T) {
	request := httptest.NewRequest("GET", "/v1/admin/homepage", nil)
	response := httptest.NewRecorder()
	(&catalog{}).adminHomepage(response, request)
	if response.Code != 401 {
		t.Fatalf("nobody signed in: status = %d, want 401", response.Code)
	}
	request.Header.Set("X-Customer-ID", "support-1")
	request.Header.Set("X-Principal-Role", "SUPPORT_AGENT")
	response = httptest.NewRecorder()
	(&catalog{}).adminHomepage(response, request)
	if response.Code != 403 {
		t.Fatalf("support agent: status = %d, want 403", response.Code)
	}
}

func TestListingEditPolicyRejectsCrossSellerAccess(t *testing.T) {
	reason, allowed := listingEditPolicy("seller-a", "seller-b", "DRAFT")
	if allowed || reason != "cross-seller" {
		t.Fatalf("cross-seller edit allowed: reason=%q allowed=%v", reason, allowed)
	}
}

func TestListingEditPolicyRejectsSuspendedSellerListing(t *testing.T) {
	reason, allowed := listingEditPolicy("seller-a", "seller-a", "SUSPENDED")
	if allowed || reason != "suspended" {
		t.Fatalf("suspended listing edit allowed: reason=%q allowed=%v", reason, allowed)
	}
}

func TestListingEditPolicyAllowsOwnEditableListing(t *testing.T) {
	for _, status := range []string{"DRAFT", "PENDING_REVIEW", "PUBLISHED", "REJECTED"} {
		reason, allowed := listingEditPolicy("seller-a", "seller-a", status)
		if !allowed || reason != "" {
			t.Fatalf("own %s listing denied: reason=%q", status, reason)
		}
	}
}

func TestNormalizeProductImageURLs(t *testing.T) {
	tests := []struct {
		name      string
		imageURLs []string
		want      []string
		wantOK    bool
	}{
		{name: "empty gallery", want: []string{}, wantOK: true},
		{name: "trims valid HTTPS URLs", imageURLs: []string{" https://images.example.com/front.jpg "}, want: []string{"https://images.example.com/front.jpg"}, wantOK: true},
		{name: "rejects HTTP", imageURLs: []string{"http://images.example.com/front.jpg"}},
		{name: "rejects missing host", imageURLs: []string{"https:///front.jpg"}},
		{name: "rejects credentials", imageURLs: []string{"https://user:pass@images.example.com/front.jpg"}},
		{name: "rejects blank entries", imageURLs: []string{"  "}},
		{name: "rejects oversized URLs", imageURLs: []string{"https://images.example.com/" + strings.Repeat("a", maxProductImageURL)}},
		{name: "caps gallery size", imageURLs: make([]string, maxProductImages+1)},
		{name: "accepts this shop's uploads", imageURLs: []string{"/media/products/seller1/0123456789abcdef.webp"}, want: []string{"/media/products/seller1/0123456789abcdef.webp"}, wantOK: true},
		{name: "rejects another shop's uploads", imageURLs: []string{"/media/products/seller2/0123456789abcdef.webp"}},
		{name: "rejects other local paths", imageURLs: []string{"/media/../secrets/0123456789abcdef.webp"}},
		{name: "rejects non-WebP uploads", imageURLs: []string{"/media/products/seller1/0123456789abcdef.png"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := normalizeProductImageURLs(test.imageURLs, "seller1")
			if ok != test.wantOK {
				t.Fatalf("normalizeProductImageURLs() accepted=%v; want %v", ok, test.wantOK)
			}
			if test.wantOK && (len(got) != len(test.want) || (len(got) > 0 && got[0] != test.want[0])) {
				t.Fatalf("normalizeProductImageURLs() = %#v; want %#v", got, test.want)
			}
		})
	}
}

func TestModerationRequiresLegalSourceState(t *testing.T) {
	tests := []struct {
		target string
		source string
		ok     bool
	}{
		{target: "REJECTED", source: "PENDING_REVIEW", ok: true},
		{target: "SUSPENDED", source: "PUBLISHED", ok: true},
		{target: "SUSPENDED", source: "PENDING_REVIEW", ok: false},
		{target: "REJECTED", source: "PUBLISHED", ok: false},
		{target: "PUBLISHED", source: "PENDING_REVIEW", ok: false},
	}
	for _, test := range tests {
		allowed := moderationTransitionAllowed(test.source, test.target)
		if allowed != test.ok {
			t.Errorf("moderationTransitionAllowed(%q, %q) = %v; want %v",
				test.source, test.target, allowed, test.ok)
		}
	}
}

func TestNormalizeImageAltsLinesUpWithPhotos(t *testing.T) {
	alts, ok := normalizeImageAlts([]string{"  Ora  nga\tpara ", ""}, 3)
	if !ok || len(alts) != 3 || alts[0] != "Ora nga para" || alts[1] != "" || alts[2] != "" {
		t.Fatalf("got %q, %v", alts, ok)
	}
	if alts, ok := normalizeImageAlts([]string{" ", ""}, 2); !ok || alts != nil {
		t.Fatalf("blank descriptions should be stored as none, got %q, %v", alts, ok)
	}
	if _, ok := normalizeImageAlts([]string{"a", "b"}, 1); ok {
		t.Fatal("more descriptions than photos must be refused")
	}
	if _, ok := normalizeImageAlts([]string{strings.Repeat("ë", 151)}, 1); ok {
		t.Fatal("a description over 150 characters must be refused")
	}
	if _, ok := normalizeImageAlts([]string{strings.Repeat("ë", 150)}, 1); !ok {
		t.Fatal("150 characters must be accepted")
	}
}
