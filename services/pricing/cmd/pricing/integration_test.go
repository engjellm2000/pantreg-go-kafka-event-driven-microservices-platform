//go:build integration

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shopclass/commerce/platform/testdb"
)

func postQuote(a *pricingApp, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/v1/quotes", strings.NewReader(body))
	request.Header.Set("X-Customer-ID", "c1")
	recorder := httptest.NewRecorder()
	a.createQuote(recorder, request)
	return recorder
}

func TestQuoteTotalsVATShippingAndCouponRedemption(t *testing.T) {
	ctx := context.Background()
	t.Setenv("PRICING_SHIPPING_FEE_MINOR", "300")
	t.Setenv("PRICING_FREE_SHIPPING_THRESHOLD_MINOR", "2000")
	a := &pricingApp{db: testdb.New(t, migrations, "migrations")}
	for _, statement := range []string{
		`INSERT INTO prices(product_id,currency,price_minor,merchant_id,merchant_name,merchant_type,vat_rate_bps,product_name)
		 VALUES('p1','EUR',1180,'s1','Seller One','PARTNER',1800,'Jacket'),('p2','EUR',1080,'s2','Seller Two','PARTNER',800,'Book')`,
		`INSERT INTO coupons(code,percent_bps,max_redemptions) VALUES('TEN',1000,1)`,
	} {
		if _, err := a.db.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	lines := `[{"productId":"p1","quantity":1},{"productId":"p2","quantity":1}]`
	recorder := postQuote(a, `{"idempotencyKey":"k1","currency":"EUR","couponCode":"ten","lines":`+lines+`}`)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("quote status = %d: %s", recorder.Code, recorder.Body.String())
	}
	var q struct {
		ID            string `json:"id"`
		SubtotalMinor int64  `json:"subtotalMinor"`
		ShippingMinor int64  `json:"shippingMinor"`
		DiscountMinor int64  `json:"discountMinor"`
		VATMinor      int64  `json:"vatMinor"`
		TotalMinor    int64  `json:"totalMinor"`
		CouponCode    string `json:"couponCode"`
		Lines         []struct {
			Name string `json:"name"`
		} `json:"lines"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &q); err != nil {
		t.Fatal(err)
	}
	// Subtotal 2260; each seller is below the 20.00 threshold (2 x 3.00
	// shipping); 10% coupon on merchandise; VAT extracted per rate.
	if q.SubtotalMinor != 2260 || q.ShippingMinor != 600 || q.DiscountMinor != 226 || q.TotalMinor != 2634 ||
		q.VATMinor != 326 || q.CouponCode != "TEN" || q.Lines[0].Name != "Jacket" {
		t.Fatalf("quote = %+v", q)
	}

	if message := a.consumeQuote(ctx, q.ID, "c1"); message != "" {
		t.Fatalf("consume quote: %s", message)
	}
	if message := a.consumeQuote(ctx, q.ID, "c1"); message == "" {
		t.Fatal("a quote was consumed twice")
	}
	var redemptions int
	_ = a.db.QueryRow(ctx, `SELECT redemptions FROM coupons WHERE code='TEN'`).Scan(&redemptions)
	if redemptions != 1 {
		t.Fatalf("coupon redemptions = %d; want 1", redemptions)
	}
	if second := postQuote(a, `{"idempotencyKey":"k2","currency":"EUR","couponCode":"TEN","lines":`+lines+`}`); second.Code != 422 {
		t.Fatalf("exhausted coupon quote status = %d; want 422", second.Code)
	}
}

func TestQuoteRejectsDuplicateLinesAndUnknownProducts(t *testing.T) {
	a := &pricingApp{db: testdb.New(t, migrations, "migrations")}
	if _, err := a.db.Exec(context.Background(), `INSERT INTO prices(product_id,currency,price_minor) VALUES('p1','EUR',1000)`); err != nil {
		t.Fatal(err)
	}
	if recorder := postQuote(a, `{"idempotencyKey":"d1","currency":"EUR","lines":[{"productId":"p1","quantity":1},{"productId":"p1","quantity":2}]}`); recorder.Code != 400 {
		t.Fatalf("duplicate line status = %d; want 400", recorder.Code)
	}
	if recorder := postQuote(a, `{"idempotencyKey":"d2","currency":"EUR","lines":[{"productId":"missing","quantity":1}]}`); recorder.Code != 422 {
		t.Fatalf("unknown product status = %d; want 422", recorder.Code)
	}
}
