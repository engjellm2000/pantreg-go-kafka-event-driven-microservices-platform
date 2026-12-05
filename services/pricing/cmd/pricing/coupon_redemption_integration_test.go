//go:build integration

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/testdb"
)

func couponTestApp(t *testing.T, couponSQL string) *pricingApp {
	t.Helper()
	a := &pricingApp{db: testdb.New(t, migrations, "migrations")}
	for _, statement := range []string{
		`INSERT INTO prices(product_id,currency,price_minor,merchant_id,merchant_name,merchant_type,vat_rate_bps,product_name)
		 VALUES('p1','EUR',5000,'s1','Seller One','PARTNER',1800,'Jacket')`,
		couponSQL,
	} {
		if _, err := a.db.Exec(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	return a
}

// quoteFor asks for a quote with a coupon as the given customer and returns
// the HTTP status, quote ID and error text.
func quoteFor(t *testing.T, a *pricingApp, customerID, key, code string) (int, string, string) {
	t.Helper()
	body := fmt.Sprintf(`{"idempotencyKey":%q,"currency":"EUR","couponCode":%q,"lines":[{"productId":"p1","quantity":1}]}`, key, code)
	request := httptest.NewRequest(http.MethodPost, "/v1/quotes", strings.NewReader(body))
	request.Header.Set("X-Customer-ID", customerID)
	recorder := httptest.NewRecorder()
	a.createQuote(recorder, request)
	var response struct {
		ID    string `json:"id"`
		Error string `json:"error"`
	}
	_ = json.Unmarshal(recorder.Body.Bytes(), &response)
	return recorder.Code, response.ID, response.Error
}

func orderEvent(t *testing.T, eventID, eventType, orderID, quoteID string) []byte {
	t.Helper()
	data := map[string]string{"orderId": orderID, "customerId": "c", "reason": "test"}
	if quoteID != "" {
		data["quoteId"] = quoteID
	}
	raw, err := json.Marshal(map[string]any{"id": eventID, "type": eventType, "version": 1,
		"correlationId": "4bf92f3577b34da6a3ce929d0e0e4736", "key": orderID, "data": data})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func couponUses(t *testing.T, a *pricingApp, code string) int64 {
	t.Helper()
	var uses int64
	if err := a.db.QueryRow(context.Background(), `SELECT redemptions FROM coupons WHERE code=$1`, code).Scan(&uses); err != nil {
		t.Fatal(err)
	}
	return uses
}

// A use is returned when its order fails or is cancelled, exactly once even
// if events are redelivered or both arrive; a completed order keeps it.
func TestCouponUseReturnedWhenOrderFailsOrIsCancelled(t *testing.T) {
	ctx := context.Background()
	a := couponTestApp(t, `INSERT INTO coupons(code,percent_bps,max_redemptions) VALUES('LIMITED',1000,2)`)
	handle := func(raw []byte) {
		t.Helper()
		if err := a.handleOrderEvent(ctx, raw); err != nil {
			t.Fatal(err)
		}
	}

	_, q1, _ := quoteFor(t, a, "c1", "k1", "LIMITED")
	_, q2, _ := quoteFor(t, a, "c2", "k2", "LIMITED")
	for _, q := range [][2]string{{q1, "c1"}, {q2, "c2"}} {
		if message := a.consumeQuote(ctx, q[0], q[1]); message != "" {
			t.Fatalf("consume %s: %s", q[0], message)
		}
	}
	if uses := couponUses(t, a, "LIMITED"); uses != 2 {
		t.Fatalf("uses = %d, want 2", uses)
	}
	if status, _, _ := quoteFor(t, a, "c3", "k3", "LIMITED"); status != http.StatusUnprocessableEntity {
		t.Fatalf("exhausted coupon quote = %d, want 422", status)
	}

	handle(orderEvent(t, "e1", contracts.OrderPlaced, "o1", q1))
	handle(orderEvent(t, "e2", contracts.OrderPlaced, "o2", q2))
	handle(orderEvent(t, "e3", contracts.OrderFailed, "o1", ""))
	if uses := couponUses(t, a, "LIMITED"); uses != 1 {
		t.Fatalf("after o1 failed uses = %d, want 1", uses)
	}
	handle(orderEvent(t, "e3", contracts.OrderFailed, "o1", ""))    // redelivered
	handle(orderEvent(t, "e4", contracts.OrderCancelled, "o1", "")) // a second ending for o1
	handle(orderEvent(t, "e5", contracts.OrderFailed, "o-no-coupon", ""))
	handle(orderEvent(t, "e6", "commerce.orders.v1.OrderConfirmed", "o2", ""))
	if uses := couponUses(t, a, "LIMITED"); uses != 1 {
		t.Fatalf("uses = %d, want 1: o1's use returned once, o2 (completed) keeps its use", uses)
	}
	var reason string
	if err := a.db.QueryRow(ctx, `SELECT release_reason FROM coupon_redemptions WHERE order_id='o1' AND released_at IS NOT NULL`).Scan(&reason); err != nil || !strings.HasPrefix(reason, "OrderFailed") {
		t.Fatalf("o1 redemption release reason = %q (%v)", reason, err)
	}
	// The returned use is available again.
	if status, _, message := quoteFor(t, a, "c3", "k4", "LIMITED"); status != http.StatusCreated {
		t.Fatalf("quote after a use was returned = %d %s, want 201", status, message)
	}
}

// A per-customer limit needs a signed-in customer, stops a second use, does
// not affect other customers, and frees again when the order fails.
func TestCouponPerCustomerLimit(t *testing.T) {
	ctx := context.Background()
	a := couponTestApp(t, `INSERT INTO coupons(code,percent_bps,max_per_customer) VALUES('WELCOME',1000,1)`)

	if status, _, message := quoteFor(t, a, "guest-abc", "g1", "WELCOME"); status != http.StatusUnprocessableEntity || message != errCouponNeedsAccount.Error() {
		t.Fatalf("guest quote = %d %q, want 422 %q", status, message, errCouponNeedsAccount)
	}
	status, q1, _ := quoteFor(t, a, "c1", "k1", "WELCOME")
	if status != http.StatusCreated {
		t.Fatalf("first quote = %d", status)
	}
	if message := a.consumeQuote(ctx, q1, "c1"); message != "" {
		t.Fatalf("consume: %s", message)
	}
	if status, _, message := quoteFor(t, a, "c1", "k2", "WELCOME"); status != http.StatusUnprocessableEntity || message != errCouponUsedByCustomer.Error() {
		t.Fatalf("second quote for c1 = %d %q, want 422 %q", status, message, errCouponUsedByCustomer)
	}
	if status, _, _ := quoteFor(t, a, "c2", "k3", "WELCOME"); status != http.StatusCreated {
		t.Fatalf("another customer's quote = %d, want 201", status)
	}

	if err := a.handleOrderEvent(ctx, orderEvent(t, "e1", contracts.OrderPlaced, "o1", q1)); err != nil {
		t.Fatal(err)
	}
	if err := a.handleOrderEvent(ctx, orderEvent(t, "e2", contracts.OrderFailed, "o1", "")); err != nil {
		t.Fatal(err)
	}
	if status, _, message := quoteFor(t, a, "c1", "k4", "WELCOME"); status != http.StatusCreated {
		t.Fatalf("quote after c1's order failed = %d %q, want 201", status, message)
	}
}

// One customer opens ten quotes with a once-per-customer coupon (each passes
// the quote-time check) and checks them all out at once: exactly one wins.
func TestCouponPerCustomerLimitHoldsUnderConcurrentCheckouts(t *testing.T) {
	ctx := context.Background()
	a := couponTestApp(t, `INSERT INTO coupons(code,percent_bps,max_per_customer) VALUES('ONCE',1000,1)`)
	quotes := make([]string, 10)
	for i := range quotes {
		status, id, message := quoteFor(t, a, "c1", fmt.Sprintf("k%d", i), "ONCE")
		if status != http.StatusCreated {
			t.Fatalf("quote %d = %d %s", i, status, message)
		}
		quotes[i] = id
	}
	var wg sync.WaitGroup
	results := make([]string, len(quotes))
	for i, id := range quotes {
		wg.Add(1)
		go func(i int, id string) {
			defer wg.Done()
			results[i] = a.consumeQuote(ctx, id, "c1")
		}(i, id)
	}
	wg.Wait()
	won, refused := 0, 0
	for _, message := range results {
		switch message {
		case "":
			won++
		case errCouponUsedByCustomer.Error():
			refused++
		default:
			t.Fatalf("unexpected result %q", message)
		}
	}
	if won != 1 || refused != len(quotes)-1 {
		t.Fatalf("won=%d refused=%d, want 1 and %d", won, refused, len(quotes)-1)
	}
	if uses := couponUses(t, a, "ONCE"); uses != 1 {
		t.Fatalf("uses = %d, want 1", uses)
	}
}

// A verified account gets one welcome coupon however often the event arrives;
// it is emailed, listed for its owner only, refused for anyone else, and gives
// 5 € off an order of at least 30 €.
func TestWelcomeCoupon(t *testing.T) {
	ctx := context.Background()
	a := couponTestApp(t, `SELECT 1`)
	customer := contracts.CustomerVerifiedData{CustomerID: "cust-new", Email: "arta@example.test", OffersOptIn: true}
	for i := 0; i < 2; i++ {
		if err := a.issueWelcomeCoupon(ctx, customer, time.Now().UTC()); err != nil {
			t.Fatal(err)
		}
	}
	var code string
	var emails int
	if err := a.db.QueryRow(ctx, `SELECT code FROM welcome_coupons WHERE customer_id='cust-new'`).Scan(&code); err != nil {
		t.Fatal(err)
	}
	if err := a.db.QueryRow(ctx, `SELECT count(*) FROM outbox WHERE topic='commerce.notifications.v1'
		AND payload->'data'->>'recipient'='arta@example.test' AND payload->'data'->>'body' LIKE '%'||$1||'%'`, code).Scan(&emails); err != nil {
		t.Fatal(err)
	}
	if emails != 1 {
		t.Fatalf("welcome emails = %d, want 1", emails)
	}

	mine := func(customerID string) string {
		request := httptest.NewRequest(http.MethodGet, "/v1/coupons/mine", nil)
		request.Header.Set("X-Customer-ID", customerID)
		recorder := httptest.NewRecorder()
		a.myCoupons(recorder, request)
		return recorder.Body.String()
	}
	if got := mine("cust-new"); !strings.Contains(got, code) {
		t.Fatalf("owner's coupons = %s, want %s", got, code)
	}
	if got := mine("someone-else"); strings.Contains(got, code) {
		t.Fatalf("another customer sees the coupon: %s", got)
	}

	// Without consent to offer emails the coupon is still issued, but not emailed.
	quiet := contracts.CustomerVerifiedData{CustomerID: "cust-quiet", Email: "besa@example.test"}
	if err := a.issueWelcomeCoupon(ctx, quiet, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	var quietEmails int
	if err := a.db.QueryRow(ctx, `SELECT count(*) FROM outbox WHERE payload->'data'->>'recipient'='besa@example.test'`).Scan(&quietEmails); err != nil {
		t.Fatal(err)
	}
	if got := mine("cust-quiet"); !strings.Contains(got, "MIRESEVINI-") || quietEmails != 0 {
		t.Fatalf("without consent: coupons %s, emails %d; want a coupon and no email", got, quietEmails)
	}

	if status, _, message := quoteFor(t, a, "someone-else", "k-1", code); status != 422 || message != errCouponOtherAccount.Error() {
		t.Fatalf("other account: %d %q", status, message)
	}
	// The seeded product costs 50,00 €: above the 30 € minimum.
	status, quoteID, message := quoteFor(t, a, "cust-new", "k-2", code)
	if status != 201 && status != 200 {
		t.Fatalf("owner's quote: %d %q", status, message)
	}
	var discount int64
	if err := a.db.QueryRow(ctx, `SELECT (breakdown->>'discountMinor')::bigint FROM quotes WHERE id=$1`, quoteID).Scan(&discount); err != nil {
		t.Fatal(err)
	}
	if discount != 500 {
		t.Fatalf("discount = %d, want 500", discount)
	}
}
