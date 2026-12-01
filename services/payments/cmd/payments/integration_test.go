//go:build integration

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/testdb"
)

func TestCashOnDeliveryCapturedOnceWithAmount(t *testing.T) {
	ctx := context.Background()
	a := &app{db: testdb.New(t, migrations, "migrations")}
	if _, err := a.db.Exec(ctx, `INSERT INTO payments(id,order_id,status,amount_minor,currency,customer_id,payment_method,provider_state)
		VALUES('pay-1','o1','AUTHORIZED',1500,'EUR','c1','COD','COD_AWAITING_DELIVERY')`); err != nil {
		t.Fatal(err)
	}
	delivered := contracts.Event[contracts.OrderDeliveredData]{ID: "delivered-1", Type: contracts.OrderDelivered,
		Data: contracts.OrderDeliveredData{OrderID: "o1", CustomerID: "c1"}}
	for i := 0; i < 2; i++ {
		if err := a.captureCashOnDelivery(ctx, delivered); err != nil {
			t.Fatal(err)
		}
	}
	var status, reference string
	_ = a.db.QueryRow(ctx, `SELECT status,provider_reference FROM payments WHERE id='pay-1'`).Scan(&status, &reference)
	if status != "CAPTURED" || reference != "COD-o1" {
		t.Fatalf("status=%s reference=%s", status, reference)
	}
	var captures int
	var amount, currency string
	_ = a.db.QueryRow(ctx, `SELECT count(*),max(payload->'data'->>'amountMinor'),max(payload->'data'->>'currency')
		FROM outbox WHERE payload->>'type'=$1`, contracts.PaymentCaptured).Scan(&captures, &amount, &currency)
	if captures != 1 || amount != "1500" || currency != "EUR" {
		t.Fatalf("captures=%d amount=%s currency=%s; want one 1500 EUR capture", captures, amount, currency)
	}
}

func TestCardPaymentIsNotCapturedByDelivery(t *testing.T) {
	ctx := context.Background()
	a := &app{db: testdb.New(t, migrations, "migrations")}
	if _, err := a.db.Exec(ctx, `INSERT INTO payments(id,order_id,status,amount_minor,currency,customer_id,payment_method)
		VALUES('pay-2','o2','PENDING',1500,'EUR','c1','RAIFFEISEN')`); err != nil {
		t.Fatal(err)
	}
	if err := a.captureCashOnDelivery(ctx, contracts.Event[contracts.OrderDeliveredData]{ID: "d2",
		Data: contracts.OrderDeliveredData{OrderID: "o2"}}); err != nil {
		t.Fatal(err)
	}
	var status string
	_ = a.db.QueryRow(ctx, `SELECT status FROM payments WHERE id='pay-2'`).Scan(&status)
	if status != "PENDING" {
		t.Fatalf("card payment status = %s; delivery must not capture it", status)
	}
}

func manualRefundRequest(orderID, key, body string) *http.Request {
	request := httptest.NewRequest(http.MethodPost, "/v1/admin/payments/"+orderID+"/manual-refund", strings.NewReader(body))
	request.SetPathValue("orderID", orderID)
	request.Header.Set("X-Principal-Role", "ADMIN")
	request.Header.Set("Idempotency-Key", key)
	return request
}

func TestReturnQueuesRefundAndManualRefundCompletesIt(t *testing.T) {
	ctx := context.Background()
	a := &app{db: testdb.New(t, migrations, "migrations")}
	if _, err := a.db.Exec(ctx, `INSERT INTO payments(id,order_id,status,amount_minor,currency,customer_id,payment_method,provider_reference,provider_state)
		VALUES('pay-3','o3','CAPTURED',1500,'EUR','c1','COD','COD-o3','CAPTURED')`); err != nil {
		t.Fatal(err)
	}
	received := contracts.Event[contracts.ReturnReceivedData]{ID: "return-1", Type: contracts.ReturnReceived,
		Data: contracts.ReturnReceivedData{ReturnID: "r1", OrderID: "o3"}}
	if err := a.queueReturnRefund(ctx, received); err != nil {
		t.Fatal(err)
	}
	var state string
	_ = a.db.QueryRow(ctx, `SELECT provider_state FROM payments WHERE id='pay-3'`).Scan(&state)
	if state != "REFUND_REQUIRED" {
		t.Fatalf("provider_state = %s; want REFUND_REQUIRED", state)
	}

	tooMuch := httptest.NewRecorder()
	a.manualRefund(tooMuch, manualRefundRequest("o3", "k-too-much", `{"amountMinor":1600,"reason":"return","reference":"BANK-1"}`))
	if tooMuch.Code != http.StatusConflict {
		t.Fatalf("over-refund status = %d; want 409", tooMuch.Code)
	}
	customer := httptest.NewRecorder()
	request := manualRefundRequest("o3", "k-customer", `{"amountMinor":100,"reason":"x","reference":"y"}`)
	request.Header.Set("X-Principal-Role", "CUSTOMER")
	a.manualRefund(customer, request)
	if customer.Code != http.StatusForbidden {
		t.Fatalf("customer refund status = %d; want 403", customer.Code)
	}

	for i := 0; i < 2; i++ { // the same idempotency key refunds once
		recorder := httptest.NewRecorder()
		a.manualRefund(recorder, manualRefundRequest("o3", "k-1", `{"amountMinor":1500,"reason":"return","reference":"BANK-1"}`))
		if recorder.Code != http.StatusOK {
			t.Fatalf("manual refund status = %d: %s", recorder.Code, recorder.Body.String())
		}
	}
	var status string
	var refunded int64
	_ = a.db.QueryRow(ctx, `SELECT status,refund_amount_minor FROM payments WHERE id='pay-3'`).Scan(&status, &refunded)
	if status != "REFUNDED" || refunded != 1500 {
		t.Fatalf("status=%s refunded=%d; want REFUNDED/1500", status, refunded)
	}
	var events int
	var raw []byte
	_ = a.db.QueryRow(ctx, `SELECT count(*),max(payload::text)::bytea FROM outbox WHERE payload->>'type'=$1`, contracts.PaymentRefunded).Scan(&events, &raw)
	var refundedEvent contracts.Event[contracts.PaymentRefundedData]
	_ = json.Unmarshal(raw, &refundedEvent)
	if events != 1 || refundedEvent.Data.RemainingMinor != 0 || refundedEvent.Data.AmountMinor != 1500 {
		t.Fatalf("PaymentRefunded events=%d data=%+v", events, refundedEvent.Data)
	}
}
