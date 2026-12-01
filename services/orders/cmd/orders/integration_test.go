//go:build integration

package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/testdb"
)

func seedOrder(t *testing.T, db *pgxpool.Pool, id, status, fraud string, inventoryReserved, reservationConfirmed bool) {
	t.Helper()
	ctx := context.Background()
	if _, err := db.Exec(ctx, `INSERT INTO orders(id,customer_id,status,total_minor,currency,idempotency_key,payment_method,
		fraud_decision,inventory_reserved,reservation_confirmed,checkout_id)
		VALUES($1,'customer-1',$2,1500,'EUR','checkout:'||$1,'COD',$3,$4,$5,'checkout-'||$1)`,
		id, status, fraud, inventoryReserved, reservationConfirmed); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO order_lines(order_id,product_id,quantity,unit_price_minor,merchant_id,merchant_name,merchant_type)
		VALUES($1,'p1',1,1500,'s1','Seller','PARTNER')`, id); err != nil {
		t.Fatal(err)
	}
}

func orderState(t *testing.T, db *pgxpool.Pool, id string) (status string, outbox map[string]int) {
	t.Helper()
	ctx := context.Background()
	if err := db.QueryRow(ctx, `SELECT status FROM orders WHERE id=$1`, id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	outbox = map[string]int{}
	rows, err := db.Query(ctx, `SELECT payload->>'type' FROM outbox WHERE event_key=$1`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var eventType string
		if err := rows.Scan(&eventType); err != nil {
			t.Fatal(err)
		}
		outbox[eventType]++
	}
	return status, outbox
}

func fraudEvent(id, orderID, decision string) contracts.Event[contracts.FraudAssessmentData] {
	return contracts.Event[contracts.FraudAssessmentData]{ID: id, Type: contracts.FraudAssessmentCompleted,
		Data: contracts.FraudAssessmentData{OrderID: orderID, Decision: decision}}
}

func TestFraudApprovalRequestsPaymentOnceInventoryIsHeld(t *testing.T) {
	ctx := context.Background()
	a := &app{db: testdb.New(t, migrations, "migrations")}
	seedOrder(t, a.db, "o1", "PENDING_FRAUD_REVIEW", "REVIEW", true, false)
	for i := 0; i < 2; i++ { // redelivery must not request payment twice
		if err := a.applyFraudAssessment(ctx, fraudEvent("fraud-1", "o1", "ALLOW")); err != nil {
			t.Fatal(err)
		}
	}
	status, outbox := orderState(t, a.db, "o1")
	if status != "PENDING_PAYMENT" || outbox[contracts.PaymentRequested] != 1 {
		t.Fatalf("status=%s outbox=%v; want PENDING_PAYMENT with one PaymentRequested", status, outbox)
	}
}

func TestFraudDenialFailsTheOrder(t *testing.T) {
	ctx := context.Background()
	a := &app{db: testdb.New(t, migrations, "migrations")}
	seedOrder(t, a.db, "o2", "PENDING_FRAUD_REVIEW", "REVIEW", true, false)
	if err := a.applyFraudAssessment(ctx, fraudEvent("fraud-2", "o2", "DENY")); err != nil {
		t.Fatal(err)
	}
	status, outbox := orderState(t, a.db, "o2")
	if status != "FAILED" || outbox[contracts.OrderFailed] != 1 || outbox[contracts.PaymentRequested] != 0 {
		t.Fatalf("status=%s outbox=%v; want FAILED with OrderFailed only", status, outbox)
	}
}

func TestCashOnDeliveryConfirmsOnlyAfterAuthorizationAndStock(t *testing.T) {
	ctx := context.Background()
	a := &app{db: testdb.New(t, migrations, "migrations")}
	authorized := func(eventID, orderID string) contracts.Event[contracts.PaymentAuthorizedData] {
		return contracts.Event[contracts.PaymentAuthorizedData]{ID: eventID, Type: contracts.PaymentAuthorized,
			Data: contracts.PaymentAuthorizedData{OrderID: orderID, PaymentID: "pay-" + orderID, PaymentMethod: "COD", AmountMinor: 1500, Currency: "EUR"}}
	}

	// Authorization before the stock is confirmed: wait.
	seedOrder(t, a.db, "o3", "PENDING_PAYMENT", "ALLOW", true, false)
	if err := a.applyPaymentAuthorized(ctx, authorized("auth-3", "o3")); err != nil {
		t.Fatal(err)
	}
	var paymentAuthorized bool
	_ = a.db.QueryRow(ctx, `SELECT payment_authorized FROM orders WHERE id='o3'`).Scan(&paymentAuthorized)
	if status, outbox := orderState(t, a.db, "o3"); status != "PENDING_PAYMENT" || !paymentAuthorized || outbox[contracts.OrderConfirmed] != 0 {
		t.Fatalf("status=%s authorized=%v outbox=%v; want waiting for stock", status, paymentAuthorized, outbox)
	}

	// Stock already confirmed: the order becomes shippable.
	seedOrder(t, a.db, "o4", "PENDING_PAYMENT", "ALLOW", true, true)
	if err := a.applyPaymentAuthorized(ctx, authorized("auth-4", "o4")); err != nil {
		t.Fatal(err)
	}
	if status, outbox := orderState(t, a.db, "o4"); status != "CONFIRMED" || outbox[contracts.OrderConfirmed] != 1 {
		t.Fatalf("status=%s outbox=%v; want CONFIRMED with OrderConfirmed", status, outbox)
	}

	// An order that already failed ignores a late authorization.
	seedOrder(t, a.db, "o5", "FAILED", "ALLOW", false, false)
	if err := a.applyPaymentAuthorized(ctx, authorized("auth-5", "o5")); err != nil {
		t.Fatal(err)
	}
	if status, outbox := orderState(t, a.db, "o5"); status != "FAILED" || len(outbox) != 0 {
		t.Fatalf("status=%s outbox=%v; want untouched", status, outbox)
	}
}

func TestPaidTransitionIsSingleShot(t *testing.T) {
	ctx := context.Background()
	a := &app{db: testdb.New(t, migrations, "migrations")}
	seedOrder(t, a.db, "o6", "CONFIRMED", "ALLOW", true, true)
	for i := 0; i < 2; i++ {
		tx, err := a.db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := markOrderPaid(ctx, tx, "o6", "customer-1", "pay-6", "COD-o6", "corr", "cause"); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if status, outbox := orderState(t, a.db, "o6"); status != "PAID" || outbox[contracts.OrderPaid] != 1 {
		t.Fatalf("status=%s outbox=%v; want one OrderPaid", status, outbox)
	}
}

// Inventory can answer before the automatic fraud check. The order must not be
// shown as "under fraud review" while the assessment is merely pending.
func TestReservationBeforeFraudAssessmentIsNotAReview(t *testing.T) {
	ctx := context.Background()
	a := &app{db: testdb.New(t, migrations, "migrations")}
	seedOrder(t, a.db, "o5", "PENDING_INVENTORY", "PENDING", false, false)
	reservation := contracts.Event[contracts.ReservationData]{ID: "res-5", Type: contracts.InventoryReservationMade,
		Data: contracts.ReservationData{OrderID: "o5"}}
	raw, err := json.Marshal(reservation)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.handleReservation(ctx, raw); err != nil {
		t.Fatal(err)
	}
	if status, _ := orderState(t, a.db, "o5"); status != "PENDING_INVENTORY" {
		t.Fatalf("status after reservation with pending fraud check = %s; want PENDING_INVENTORY", status)
	}
	if err := a.applyFraudAssessment(ctx, fraudEvent("fraud-5", "o5", "ALLOW")); err != nil {
		t.Fatal(err)
	}
	status, outbox := orderState(t, a.db, "o5")
	if status != "PENDING_PAYMENT" || outbox[contracts.PaymentRequested] != 1 {
		t.Fatalf("status=%s outbox=%v; want PENDING_PAYMENT with one PaymentRequested", status, outbox)
	}
}

// The account page shows what each order contained; the list and detail
// endpoints return the recorded line snapshots (one query per page).
func TestOrderListAndDetailIncludeLines(t *testing.T) {
	a := &app{db: testdb.New(t, migrations, "migrations")}
	seedOrder(t, a.db, "order-a", "CONFIRMED", "ALLOW", true, true)
	seedOrder(t, a.db, "order-b", "CONFIRMED", "ALLOW", true, true)
	if _, err := a.db.Exec(context.Background(), `DELETE FROM order_lines`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec(context.Background(), `INSERT INTO order_lines
		(order_id,product_id,quantity,unit_price_minor,merchant_name,product_name)
		VALUES ('order-a','tv',1,32900,'ShopClass','Samsung TV'),('order-a','buds',2,19900,'ShopClass','Galaxy Buds')`); err != nil {
		t.Fatal(err)
	}

	list := httptest.NewRecorder()
	request := httptest.NewRequest("GET", "/v1/orders", nil)
	request.Header.Set("X-Customer-ID", "customer-1")
	a.list(list, request)
	var orders []order
	if err := json.Unmarshal(list.Body.Bytes(), &orders); err != nil || list.Code != 200 {
		t.Fatalf("list: %d %s", list.Code, list.Body.String())
	}
	byID := map[string]order{}
	for _, o := range orders {
		byID[o.ID] = o
	}
	if got := byID["order-a"].Lines; len(got) != 2 || got[0].Name != "Galaxy Buds" || got[0].Quantity != 2 || got[1].UnitPriceMinor != 32900 {
		t.Fatalf("order-a lines = %+v", got)
	}
	if got := byID["order-b"].Lines; got == nil || len(got) != 0 {
		t.Fatalf("order without lines should return [], got %#v", got)
	}

	detail := httptest.NewRecorder()
	request = httptest.NewRequest("GET", "/v1/orders/order-a", nil)
	request.SetPathValue("id", "order-a")
	request.Header.Set("X-Customer-ID", "customer-1")
	a.get(detail, request)
	var one order
	if err := json.Unmarshal(detail.Body.Bytes(), &one); err != nil || len(one.Lines) != 2 {
		t.Fatalf("detail: %d %s", detail.Code, detail.Body.String())
	}
}
