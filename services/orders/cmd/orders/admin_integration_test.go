//go:build integration

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopclass/commerce/platform/testdb"
)

func insertAdminOrder(t *testing.T, db *pgxpool.Pool, id, status, email, phone string, total int64, createdAt time.Time) {
	t.Helper()
	if _, err := db.Exec(t.Context(), `INSERT INTO orders(id,customer_id,status,total_minor,currency,idempotency_key,payment_method,
		contact_name,contact_email,contact_phone,delivery_address,delivery_city,delivery_postal_code,created_at,updated_at)
		VALUES($1,'customer-1',$2,$3,'EUR','key-'||$1,'COD','Ana Krasniqi',$4,$5,'Rruga 1','Prishtinë','10000',$6,$6)`,
		id, status, total, email, phone, createdAt); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(t.Context(), `INSERT INTO order_lines(order_id,product_id,product_name,quantity,unit_price_minor,merchant_id,merchant_name)
		VALUES($1,'p1','Ora',2,1000,'s1','Dyqani')`, id); err != nil {
		t.Fatal(err)
	}
}

func adminGet(t *testing.T, handler http.HandlerFunc, path, id string, query url.Values) (int, []byte) {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, path+"?"+query.Encode(), nil)
	request.SetPathValue("id", id)
	request.Header.Set("X-Principal-Role", "SUPPORT_AGENT")
	recorder := httptest.NewRecorder()
	handler(recorder, request)
	return recorder.Code, recorder.Body.Bytes()
}

func TestAdminOrderSearch(t *testing.T) {
	a := &app{db: testdb.New(t, migrations, "migrations")}
	now := time.Now().UTC()
	insertAdminOrder(t, a.db, "abcd1234aaaaaaaaaaaaaaaaaaaaaaaa", "PAID", "Ana@Example.com", "+383 44 123 456", 2000, now.Add(-time.Hour))
	insertAdminOrder(t, a.db, "abcd9999bbbbbbbbbbbbbbbbbbbbbbbb", "CONFIRMED", "gent@example.com", "045 999 888", 3000, now.Add(-2*time.Hour))
	for i := range 55 {
		id := "ffff" + time.Duration(i).String() + "cccccccccccccccccccccccccc"
		insertAdminOrder(t, a.db, id[:32], "CANCELLED", "bulk@example.com", "049000000", 100, now.Add(-time.Duration(3+i)*time.Hour))
	}
	search := func(query url.Values) adminOrderPage {
		t.Helper()
		status, body := adminGet(t, a.adminOrders, "/v1/admin/orders", "", query)
		var page adminOrderPage
		if status != 200 || json.Unmarshal(body, &page) != nil {
			t.Fatalf("%v: %d %s", query, status, body)
		}
		return page
	}
	if page := search(url.Values{"q": {"#ABCD1234"}}); len(page.Items) != 1 || page.Items[0].ID != "abcd1234aaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatalf("prefix search: %+v", page.Items)
	}
	if page := search(url.Values{"q": {"ana@example.com"}}); len(page.Items) != 1 || page.Items[0].ContactEmail != "Ana@Example.com" || page.Items[0].ItemCount != 2 {
		t.Fatalf("email search: %+v", page.Items)
	}
	if page := search(url.Values{"q": {"044 123 456"}}); len(page.Items) != 1 {
		t.Fatalf("phone search with 0 prefix: %+v", page.Items)
	}
	if page := search(url.Values{"q": {"+38345999888"}}); len(page.Items) != 1 || page.Items[0].Status != "CONFIRMED" {
		t.Fatalf("phone search with +383: %+v", page.Items)
	}
	if page := search(url.Values{"status": {"CONFIRMED"}}); len(page.Items) != 1 {
		t.Fatalf("status filter: %+v", page.Items)
	}
	first := search(url.Values{})
	if len(first.Items) != 50 || first.NextCursor == "" || first.Items[0].ID != "abcd1234aaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatalf("first page: %d items, cursor %q", len(first.Items), first.NextCursor)
	}
	second := search(url.Values{"cursor": {first.NextCursor}})
	if len(second.Items) != 7 || second.NextCursor != "" {
		t.Fatalf("second page: %d items, cursor %q", len(second.Items), second.NextCursor)
	}
	if status, _ := adminGet(t, a.adminOrders, "/v1/admin/orders", "", url.Values{"q": {"hello"}}); status != 400 {
		t.Fatalf("unsupported query status = %d, want 400", status)
	}

	status, body := adminGet(t, a.adminOrder, "/v1/admin/orders/x", "abcd1234aaaaaaaaaaaaaaaaaaaaaaaa", nil)
	var detail adminOrderDetail
	if status != 200 || json.Unmarshal(body, &detail) != nil {
		t.Fatalf("detail: %d %s", status, body)
	}
	if detail.Contact.Phone != "+383 44 123 456" || detail.Delivery.City != "Prishtinë" || len(detail.Lines) != 1 || detail.Lines[0].MerchantID != "s1" {
		t.Fatalf("detail = %+v", detail)
	}
	if status, _ := adminGet(t, a.adminOrder, "/v1/admin/orders/x", "missing", nil); status != 404 {
		t.Fatalf("missing order status = %d, want 404", status)
	}
}

func TestAdminOrderSummary(t *testing.T) {
	a := &app{db: testdb.New(t, migrations, "migrations")}
	now := time.Now().UTC()
	insertAdminOrder(t, a.db, "11111111aaaaaaaaaaaaaaaaaaaaaaaa", "PAID", "a@example.com", "044000001", 2000, now)
	insertAdminOrder(t, a.db, "22222222aaaaaaaaaaaaaaaaaaaaaaaa", "CONFIRMED", "b@example.com", "044000002", 3000, now)
	insertAdminOrder(t, a.db, "33333333aaaaaaaaaaaaaaaaaaaaaaaa", "CANCELLED", "c@example.com", "044000003", 9000, now)
	insertAdminOrder(t, a.db, "44444444aaaaaaaaaaaaaaaaaaaaaaaa", "PAID", "d@example.com", "044000004", 4000, now.Add(-72*time.Hour))
	insertAdminOrder(t, a.db, "55555555aaaaaaaaaaaaaaaaaaaaaaaa", "PAID", "e@example.com", "044000005", 4000, now.Add(-10*24*time.Hour))

	status, body := adminGet(t, a.adminOrderSummary, "/v1/admin/orders/summary", "", nil)
	var summary adminOrderSummaryResponse
	if status != 200 || json.Unmarshal(body, &summary) != nil {
		t.Fatalf("summary: %d %s", status, body)
	}
	if summary.ByStatus["PAID"] != 3 || summary.ByStatus["CANCELLED"] != 1 {
		t.Fatalf("by status = %v", summary.ByStatus)
	}
	if summary.Today.Count != 2 || summary.Today.TotalMinor != 5000 || summary.Today.PaidCount != 1 {
		t.Fatalf("today = %+v", summary.Today)
	}
	if summary.Last7Days.Count != 3 || summary.Last7Days.TotalMinor != 9000 || summary.Last7Days.PaidCount != 2 {
		t.Fatalf("last 7 days = %+v", summary.Last7Days)
	}
}
