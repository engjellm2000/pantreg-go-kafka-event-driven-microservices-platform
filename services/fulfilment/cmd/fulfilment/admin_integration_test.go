//go:build integration

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/shopclass/commerce/platform/testdb"
)

const kosovoIBAN = "XK051212012345678906"

func asStaff(request *http.Request, role string) *http.Request {
	request.Header.Set("X-Principal-Role", role)
	request.Header.Set("X-Customer-ID", "staff-"+role)
	request.Header.Set("X-Customer-Email", strings.ToLower(role)+"@pantreg.example")
	return request
}

func customerReturn(s *service, orderID, customerID, extra string) *httptest.ResponseRecorder {
	body := `{"orderId":"` + orderID + `","reason":"CHANGED_MIND"` + extra + `}`
	request := httptest.NewRequest(http.MethodPost, "/v1/returns", strings.NewReader(body))
	request.Header.Set("X-Customer-ID", customerID)
	recorder := httptest.NewRecorder()
	s.createReturn(recorder, request)
	return recorder
}

func adminReturnList(t *testing.T, s *service, role string, query url.Values) (int, []map[string]any) {
	t.Helper()
	recorder := httptest.NewRecorder()
	s.listAdminReturns(recorder, asStaff(httptest.NewRequest(http.MethodGet, "/v1/admin/returns?"+query.Encode(), nil), role))
	var items []map[string]any
	if recorder.Code == http.StatusOK {
		if err := json.Unmarshal(recorder.Body.Bytes(), &items); err != nil {
			t.Fatal(err)
		}
	}
	return recorder.Code, items
}

func reviewAs(s *service, role, returnID, status, note string) int {
	request := asStaff(httptest.NewRequest(http.MethodPatch, "/v1/admin/returns/"+returnID,
		strings.NewReader(`{"status":"`+status+`","note":"`+note+`"}`)), role)
	request.SetPathValue("id", returnID)
	recorder := httptest.NewRecorder()
	s.reviewReturn(recorder, request)
	return recorder.Code
}

func receiveAs(s *service, role, returnID string) int {
	request := asStaff(httptest.NewRequest(http.MethodPost, "/v1/admin/returns/"+returnID+"/receive",
		strings.NewReader(`{"restock":true}`)), role)
	request.SetPathValue("id", returnID)
	recorder := httptest.NewRecorder()
	s.receiveReturn(recorder, request)
	return recorder.Code
}

// placeCashOrder creates, confirms (cash on delivery) and delivers an order.
func placeCashOrder(t *testing.T, s *service, orderID, customerID string) {
	t.Helper()
	placeShipments(t, s, orderID, customerID)
	if err := s.markConfirmed(context.Background(), "confirmed-"+orderID, "corr", orderID, "COD"); err != nil {
		t.Fatal(err)
	}
	deliver(t, s, orderID)
}

func returnID(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	var created map[string]any
	if recorder.Code != http.StatusCreated || json.Unmarshal(recorder.Body.Bytes(), &created) != nil {
		t.Fatalf("return: %d %s", recorder.Code, recorder.Body)
	}
	return created["id"].(string)
}

func TestOrderConfirmedRecordsPaymentMethod(t *testing.T) {
	s := &service{db: testdb.New(t, migrations, "migrations")}
	placeShipments(t, s, "cash-order", "c1")
	if err := s.markConfirmed(context.Background(), "confirmed-cash", "corr", "cash-order", "COD"); err != nil {
		t.Fatal(err)
	}
	placeShipments(t, s, "card-order", "c1")
	if err := s.markReady(context.Background(), "paid-card", "corr", "card-order"); err != nil {
		t.Fatal(err)
	}
	for orderID, want := range map[string]string{"cash-order": "COD", "card-order": ""} {
		var method, status string
		if err := s.db.QueryRow(context.Background(), `SELECT COALESCE(payment_method,''),status FROM shipments WHERE order_id=$1`, orderID).
			Scan(&method, &status); err != nil {
			t.Fatal(err)
		}
		if method != want || status != "READY" {
			t.Errorf("%s: method %q status %s, want %q READY", orderID, method, status, want)
		}
	}
}

func TestCashReturnRequiresRefundAccount(t *testing.T) {
	s := &service{db: testdb.New(t, migrations, "migrations")}
	placeCashOrder(t, s, "cash-order", "c1")

	if recorder := customerReturn(s, "cash-order", "c1", ""); recorder.Code != 400 || !strings.Contains(recorder.Body.String(), "IBAN") {
		t.Fatalf("no IBAN: %d %s", recorder.Code, recorder.Body)
	}
	if recorder := customerReturn(s, "cash-order", "c1", `,"refundIban":"XK051212012345678907","refundAccountHolder":"Ana Krasniqi"`); recorder.Code != 400 {
		t.Fatalf("bad checksum: %d %s", recorder.Code, recorder.Body)
	}
	if recorder := customerReturn(s, "cash-order", "c1", `,"refundIban":"`+kosovoIBAN+`","refundAccountHolder":" "`); recorder.Code != 400 {
		t.Fatalf("no holder: %d %s", recorder.Code, recorder.Body)
	}
	recorder := customerReturn(s, "cash-order", "c1", `,"refundIban":"xk05 1212 0123 4567 8906","refundAccountHolder":"Ana Krasniqi"`)
	if recorder.Code != 201 || !strings.Contains(recorder.Body.String(), `"refundIbanLast4":"8906"`) || strings.Contains(recorder.Body.String(), kosovoIBAN) {
		t.Fatalf("valid IBAN: %d %s", recorder.Code, recorder.Body)
	}
	var stored string
	if err := s.db.QueryRow(context.Background(), `SELECT refund_iban FROM return_requests WHERE order_id='cash-order'`).Scan(&stored); err != nil || stored != kosovoIBAN {
		t.Fatalf("stored IBAN = %q (%v)", stored, err)
	}

	// A card order is refunded to the card: no IBAN asked for, none kept.
	placeShipments(t, s, "card-order", "c1")
	deliver(t, s, "card-order")
	if recorder := customerReturn(s, "card-order", "c1", `,"refundIban":"`+kosovoIBAN+`","refundAccountHolder":"Ana"`); recorder.Code != 201 ||
		strings.Contains(recorder.Body.String(), "refundIban") {
		t.Fatalf("card order: %d %s", recorder.Code, recorder.Body)
	}
}

func TestRefundIbanVisibleOnlyToFinanceRoles(t *testing.T) {
	s := &service{db: testdb.New(t, migrations, "migrations")}
	placeCashOrder(t, s, "cash-order", "c1")
	returnID(t, customerReturn(s, "cash-order", "c1", `,"refundIban":"`+kosovoIBAN+`","refundAccountHolder":"Ana Krasniqi"`))

	for role, seesAccount := range map[string]bool{"FINANCE_AGENT": true, "ADMIN": true, "SUPPORT_AGENT": false, "WAREHOUSE_AGENT": false} {
		status, items := adminReturnList(t, s, role, url.Values{"orderId": {"cash-order"}})
		if status != 200 || len(items) != 1 {
			t.Fatalf("%s: %d %v", role, status, items)
		}
		_, hasIBAN := items[0]["refundIban"]
		_, hasHolder := items[0]["refundAccountHolder"]
		if hasIBAN != seesAccount || hasHolder != seesAccount || items[0]["refundIbanLast4"] != "8906" {
			t.Errorf("%s: %v", role, items[0])
		}
	}
	if status, _ := adminReturnList(t, s, "CUSTOMER", url.Values{}); status != 403 {
		t.Fatalf("customer list status = %d", status)
	}
	if _, items := adminReturnList(t, s, "ADMIN", url.Values{"orderId": {"other"}}); len(items) != 0 {
		t.Fatalf("order filter leaked: %v", items)
	}
	if _, items := adminReturnList(t, s, "ADMIN", url.Values{"status": {"APPROVED"}}); len(items) != 0 {
		t.Fatalf("status filter leaked: %v", items)
	}
}

func TestRefundAccountsClearedAfter90Days(t *testing.T) {
	s := &service{db: testdb.New(t, migrations, "migrations")}
	for _, orderID := range []string{"received-old", "rejected-old", "received-recent"} {
		placeCashOrder(t, s, orderID, "c1")
		returnID(t, customerReturn(s, orderID, "c1", `,"refundIban":"`+kosovoIBAN+`","refundAccountHolder":"Ana"`))
	}
	ctx := context.Background()
	for _, sql := range []string{
		`UPDATE return_requests SET status='RECEIVED',decided_at=now()-interval '100 days',received_at=now()-interval '91 days' WHERE order_id='received-old'`,
		`UPDATE return_requests SET status='REJECTED',decided_at=now()-interval '91 days' WHERE order_id='rejected-old'`,
		`UPDATE return_requests SET status='RECEIVED',decided_at=now()-interval '12 days',received_at=now()-interval '10 days' WHERE order_id='received-recent'`,
	} {
		if _, err := s.db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	cleared, err := s.clearRefundAccounts(ctx)
	if err != nil || cleared != 2 {
		t.Fatalf("cleared %d (%v), want 2", cleared, err)
	}
	for orderID, kept := range map[string]bool{"received-old": false, "rejected-old": false, "received-recent": true} {
		var iban, holder, last4 string
		if err := s.db.QueryRow(ctx, `SELECT COALESCE(refund_iban,''),COALESCE(refund_account_holder,''),COALESCE(refund_iban_last4,'')
			FROM return_requests WHERE order_id=$1`, orderID).Scan(&iban, &holder, &last4); err != nil {
			t.Fatal(err)
		}
		if (iban != "") != kept || (holder != "") != kept || last4 != "8906" {
			t.Errorf("%s: iban %q holder %q last4 %q", orderID, iban, holder, last4)
		}
	}
}

func TestWarehouseCanReceiveButNotReview(t *testing.T) {
	s := &service{db: testdb.New(t, migrations, "migrations")}
	placeCashOrder(t, s, "cash-order", "c1")
	id := returnID(t, customerReturn(s, "cash-order", "c1", `,"refundIban":"`+kosovoIBAN+`","refundAccountHolder":"Ana"`))

	if code := reviewAs(s, "WAREHOUSE_AGENT", id, "APPROVED", "ok"); code != 403 {
		t.Fatalf("warehouse review = %d, want 403", code)
	}
	if code := reviewAs(s, "FINANCE_AGENT", id, "APPROVED", "ok"); code != 403 {
		t.Fatalf("finance review = %d, want 403", code)
	}
	if code := reviewAs(s, "SUPPORT_AGENT", id, "APPROVED", "ok"); code != 200 {
		t.Fatalf("support review = %d, want 200", code)
	}
	if code := receiveAs(s, "FINANCE_AGENT", id); code != 403 {
		t.Fatalf("finance receive = %d, want 403", code)
	}
	if code := receiveAs(s, "WAREHOUSE_AGENT", id); code != 200 {
		t.Fatalf("warehouse receive = %d, want 200", code)
	}
}

func TestReturnDecisionRecordsAudit(t *testing.T) {
	s := &service{db: testdb.New(t, migrations, "migrations")}
	placeCashOrder(t, s, "cash-order", "c1")
	id := returnID(t, customerReturn(s, "cash-order", "c1", `,"refundIban":"`+kosovoIBAN+`","refundAccountHolder":"Ana"`))
	if code := reviewAs(s, "WAREHOUSE_AGENT", id, "APPROVED", "ok"); code != 403 {
		t.Fatalf("refused review = %d", code)
	}
	if got := countOutbox(t, s, "commerce.audit.v1.AdminActionRecorded"); got != 0 {
		t.Fatalf("a refused action left %d audit rows", got)
	}
	if code := reviewAs(s, "SUPPORT_AGENT", id, "APPROVED", "Kthim i pranuar"); code != 200 {
		t.Fatalf("review = %d", code)
	}
	if code := receiveAs(s, "ADMIN", id); code != 200 {
		t.Fatalf("receive = %d", code)
	}
	rows, err := s.db.Query(context.Background(), `SELECT topic,payload->'data'->>'action',payload->'data'->>'actorEmail',payload->'data'->>'targetId'
		FROM outbox WHERE payload->>'type'='commerce.audit.v1.AdminActionRecorded' ORDER BY occurred_at`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var topic, action, email, target string
		if err := rows.Scan(&topic, &action, &email, &target); err != nil {
			t.Fatal(err)
		}
		got = append(got, topic+" "+action+" "+email+" "+target)
	}
	want := []string{
		"commerce.audit.v1 return.approve support_agent@pantreg.example " + id,
		"commerce.audit.v1 return.receive admin@pantreg.example " + id,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("audit rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestAdminShipmentsListAndFilters(t *testing.T) {
	s := &service{db: testdb.New(t, migrations, "migrations")}
	placeCashOrder(t, s, "delivered-order", "c1")
	placeShipments(t, s, "ready-old", "c2")
	placeShipments(t, s, "ready-new", "c3")
	ctx := context.Background()
	if _, err := s.db.Exec(ctx, `UPDATE shipments SET status='READY',created_at=now()-interval '2 days' WHERE order_id='ready-old'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(ctx, `UPDATE shipments SET status='READY' WHERE order_id='ready-new'`); err != nil {
		t.Fatal(err)
	}
	list := func(role string, query url.Values) (int, adminShipmentPage) {
		recorder := httptest.NewRecorder()
		s.adminShipments(recorder, asStaff(httptest.NewRequest(http.MethodGet, "/v1/admin/shipments?"+query.Encode(), nil), role))
		var page adminShipmentPage
		if recorder.Code == 200 {
			if err := json.Unmarshal(recorder.Body.Bytes(), &page); err != nil {
				t.Fatal(err)
			}
		}
		return recorder.Code, page
	}
	status, ready := list("WAREHOUSE_AGENT", url.Values{"status": {"READY"}})
	if status != 200 || len(ready.Items) != 2 || ready.Items[0].OrderID != "ready-old" {
		t.Fatalf("ready shipments oldest first: %d %+v", status, ready.Items)
	}
	first := ready.Items[0]
	if first.RecipientName != "Ardit" || first.City != "Prishtine" || first.ItemCount != 1 || first.SellerName != "One" {
		t.Fatalf("shipment fields: %+v", first)
	}
	if _, byOrder := list("SUPPORT_AGENT", url.Values{"orderId": {"delivered-order"}}); len(byOrder.Items) != 1 ||
		byOrder.Items[0].Status != "DELIVERED" || byOrder.Items[0].PaymentMethod != "COD" {
		t.Fatalf("order filter: %+v", byOrder.Items)
	}
	if status, _ := list("FINANCE_AGENT", url.Values{}); status != 403 {
		t.Fatalf("finance status = %d, want 403", status)
	}
	if status, _ := list("ADMIN", url.Values{"status": {"LOST"}}); status != 400 {
		t.Fatalf("unknown status = %d, want 400", status)
	}
}
