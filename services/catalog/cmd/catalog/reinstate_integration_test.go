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

func insertListing(t *testing.T, c *catalog, id, sellerID, status string) {
	t.Helper()
	if _, err := c.db.Exec(context.Background(), `INSERT INTO products(id,sku,name,price_minor,currency,merchant_id,merchant_name,merchant_type,
		seller_owner_id,listing_status,published) VALUES($1,'SKU-'||$1,'Ora',1000,'EUR',$2,'Dyqani','PARTNER',$2,$3::text,$3::text='PUBLISHED')`,
		id, sellerID, status); err != nil {
		t.Fatal(err)
	}
}

func listingState(t *testing.T, c *catalog, id string) string {
	t.Helper()
	var state string
	if err := c.db.QueryRow(context.Background(), `SELECT listing_status||' '||published::text||' '||COALESCE(suspended_from_status,'-')
		FROM products WHERE id=$1`, id).Scan(&state); err != nil {
		t.Fatal(err)
	}
	return state
}

func sellerEvent(t *testing.T, id, eventType, sellerID string) []byte {
	t.Helper()
	raw, err := json.Marshal(contracts.Event[contracts.SellerData]{ID: id, Type: eventType, CorrelationID: "corr-" + id,
		Data: contracts.SellerData{SellerID: sellerID, Name: "Dyqani"}})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func staffAction(handler http.HandlerFunc, id, role string) int {
	request := httptest.NewRequest(http.MethodPost, "/v1/admin/products/"+id, nil)
	request.SetPathValue("id", id)
	request.Header.Set("X-Principal-Role", role)
	request.Header.Set("X-Customer-ID", "staff-"+strings.ToLower(role))
	request.Header.Set("X-Customer-Email", strings.ToLower(role)+"@pantreg.example")
	recorder := httptest.NewRecorder()
	handler(recorder, request)
	return recorder.Code
}

func expectStates(t *testing.T, c *catalog, want map[string]string) {
	t.Helper()
	for id, state := range want {
		if got := listingState(t, c, id); got != state {
			t.Errorf("%s: %q, want %q", id, got, state)
		}
	}
}

// Reinstating a shop puts each listing back where the shop's suspension found
// it; a listing an admin suspended on its own stays suspended.
func TestSellerReinstatementRestoresListings(t *testing.T) {
	c := &catalog{db: testdb.New(t, migrations, "migrations")}
	ctx := context.Background()
	for id, status := range map[string]string{"pub": "PUBLISHED", "draft": "DRAFT", "review": "PENDING_REVIEW", "rejected": "REJECTED", "admin-suspended": "PUBLISHED"} {
		insertListing(t, c, id, "s1", status)
	}
	insertListing(t, c, "other", "s2", "PUBLISHED")
	if code := staffAction(c.suspendListing, "admin-suspended", "ADMIN"); code != 200 {
		t.Fatalf("admin suspension = %d", code)
	}

	if err := c.handleSellerEvent(ctx, sellerEvent(t, "suspended-1", contracts.SellerSuspended, "s1")); err != nil {
		t.Fatal(err)
	}
	expectStates(t, c, map[string]string{
		"pub": "SUSPENDED false PUBLISHED", "draft": "SUSPENDED false DRAFT", "review": "SUSPENDED false PENDING_REVIEW",
		"rejected": "SUSPENDED false REJECTED", "admin-suspended": "SUSPENDED false -", "other": "PUBLISHED true -",
	})

	reinstated := sellerEvent(t, "reinstated-1", contracts.SellerReinstated, "s1")
	for range 2 { // a redelivered event changes nothing more
		if err := c.handleSellerEvent(ctx, reinstated); err != nil {
			t.Fatal(err)
		}
	}
	expectStates(t, c, map[string]string{
		"pub": "PUBLISHED true -", "draft": "DRAFT false -", "review": "PENDING_REVIEW false -",
		"rejected": "REJECTED false -", "admin-suspended": "SUSPENDED false -", "other": "PUBLISHED true -",
	})

	rows, err := c.db.Query(ctx, `SELECT payload->'data'->>'name',COALESCE(payload->>'causationId',''),event_key FROM outbox
		WHERE payload->>'type'=$1 ORDER BY occurred_at`, contracts.ProductPublished)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var published []string
	for rows.Next() {
		var name, causation, key string
		if err := rows.Scan(&name, &causation, &key); err != nil {
			t.Fatal(err)
		}
		published = append(published, key+" "+name+" "+causation)
	}
	if strings.Join(published, ",") != "pub Ora reinstated-1" {
		t.Fatalf("ProductPublished events: %q", published)
	}
}

// Listings suspended before suspended_from_status existed cannot be told
// apart from admin suspensions, so reinstatement sends them back to review.
func TestLegacySuspendedListingsGoToReview(t *testing.T) {
	c := &catalog{db: testdb.New(t, migrations, "migrations")}
	ctx := context.Background()
	insertListing(t, c, "legacy", "s1", "SUSPENDED")
	migration, err := migrations.ReadFile("migrations/006_suspended_from_status.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.db.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	expectStates(t, c, map[string]string{"legacy": "SUSPENDED false PENDING_REVIEW"})
	if err := c.handleSellerEvent(ctx, sellerEvent(t, "reinstated-1", contracts.SellerReinstated, "s1")); err != nil {
		t.Fatal(err)
	}
	expectStates(t, c, map[string]string{"legacy": "PENDING_REVIEW false -"})
	var announced int
	if err := c.db.QueryRow(ctx, `SELECT count(*) FROM outbox WHERE payload->>'type'=$1`, contracts.ProductPublished).Scan(&announced); err != nil || announced != 0 {
		t.Fatalf("ProductPublished events = %d (%v)", announced, err)
	}
}

func TestListingModerationRecordsAudit(t *testing.T) {
	sellers := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"sellerId":"s1","sellerName":"Dyqani","termsAccepted":true}`))
	}))
	defer sellers.Close()
	t.Setenv("SELLERS_URL", sellers.URL)
	t.Setenv("AUTH_GATEWAY_SECRET", "secret")
	c := &catalog{db: testdb.New(t, migrations, "migrations")}
	ctx := context.Background()
	insertListing(t, c, "to-approve", "s1", "PENDING_REVIEW")
	insertListing(t, c, "to-reject", "s1", "PENDING_REVIEW")
	insertListing(t, c, "to-suspend", "s1", "PUBLISHED")
	if _, err := c.db.Exec(ctx, `INSERT INTO homepage_content(id,draft_config) VALUES(1,'{}') ON CONFLICT (id) DO UPDATE SET draft_config='{}'`); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		name    string
		handler http.HandlerFunc
		id      string
		role    string
		want    int
	}{
		{"support approve", c.approveListing, "to-approve", "SUPPORT_AGENT", 403},
		{"finance publish", c.publishHomepageDraft, "", "FINANCE_AGENT", 403},
		{"approve", c.approveListing, "to-approve", "ADMIN", 200},
		{"reject", c.rejectListing, "to-reject", "ADMIN", 200},
		{"suspend", c.suspendListing, "to-suspend", "ADMIN", 200},
		{"publish homepage", c.publishHomepageDraft, "", "SUPER_ADMIN", 200},
	} {
		if code := staffAction(step.handler, step.id, step.role); code != step.want {
			t.Fatalf("%s: %d, want %d", step.name, code, step.want)
		}
	}
	rows, err := c.db.Query(ctx, `SELECT payload->'data'->>'action',event_key,payload->'data'->>'actorEmail' FROM outbox
		WHERE topic='commerce.audit.v1' ORDER BY occurred_at`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var action, key, email string
		if err := rows.Scan(&action, &key, &email); err != nil {
			t.Fatal(err)
		}
		got = append(got, action+" "+key+" "+email)
	}
	want := []string{
		"listing.approve to-approve admin@pantreg.example",
		"listing.reject to-reject admin@pantreg.example",
		"listing.suspend to-suspend admin@pantreg.example",
		"homepage.publish homepage super_admin@pantreg.example",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("audit rows:\n%s", strings.Join(got, "\n"))
	}
}
