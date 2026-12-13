//go:build integration

package main

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/testdb"
)

func payoutEvent(t *testing.T, id, sellerID, email string) []byte {
	t.Helper()
	raw, err := json.Marshal(contracts.Event[contracts.SellerPayoutAccountData]{ID: id, Type: contracts.SellerPayoutAccountChanged,
		Data: contracts.SellerPayoutAccountData{SellerID: sellerID, StoreName: "Dyqani", ContactEmail: email, IBANLast4: "8906"}})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// A payout account change emails the shop once per event, at the address in
// the event or, failing that, the one kept from the shop's approval.
func TestPayoutAccountChangeQueuesEmail(t *testing.T) {
	a := &app{db: testdb.New(t, migrations, "migrations")}
	ctx := context.Background()
	if _, err := a.db.Exec(ctx, `INSERT INTO seller_contacts(seller_id,store_name,contact_email) VALUES('s2','Tjetri','kept@example.com')`); err != nil {
		t.Fatal(err)
	}
	for _, raw := range [][]byte{
		payoutEvent(t, "e1", "s1", "shop@example.com"),
		payoutEvent(t, "e1", "s1", "shop@example.com"),
		payoutEvent(t, "e2", "s2", ""),
		payoutEvent(t, "e3", "unknown", ""),
	} {
		if err := a.handleSellerEvent(ctx, raw); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := a.db.Query(ctx, `SELECT recipient FROM email_deliveries WHERE subject='Llogaria bankare e dyqanit u ndryshua | Pantreg' ORDER BY recipient`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var recipients []string
	for rows.Next() {
		var recipient string
		if err := rows.Scan(&recipient); err != nil {
			t.Fatal(err)
		}
		recipients = append(recipients, recipient)
	}
	if len(recipients) != 2 || recipients[0] != "kept@example.com" || recipients[1] != "shop@example.com" {
		t.Fatalf("recipients = %v", recipients)
	}
}
