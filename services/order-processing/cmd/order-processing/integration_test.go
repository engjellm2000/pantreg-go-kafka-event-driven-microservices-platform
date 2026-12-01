//go:build integration

package main

import (
	"context"
	"sync"
	"testing"

	"github.com/shopclass/commerce/platform/ids"
	"github.com/shopclass/commerce/platform/testdb"
)

// OrderPlaced (orders topic) and ReservationMade (inventory topic) for the same
// order are consumed by different consumer groups and routinely arrive at the
// same moment. Both used to find no workflow row, both INSERTed, and the loser
// failed on order_workflows_pkey. Unique violations are permanent to the
// consumer, so that event went straight to the DLQ (seen under load tests).
func TestConcurrentFirstTransitionsForOneOrderBothApply(t *testing.T) {
	a := &app{db: testdb.New(t, migrations, "migrations")}
	ctx := context.Background()

	for round := 0; round < 25; round++ {
		orderID := ids.New()
		start := make(chan struct{})
		errs := make(chan error, 2)
		var wg sync.WaitGroup
		for _, step := range []struct{ customer, status string }{
			{customer: "customer-1", status: "PROCESSING"},
			{customer: "", status: "AWAITING_PAYMENT"},
		} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				errs <- a.transition(ctx, ids.New(), "corr", orderID, step.customer, step.status, "")
			}()
		}
		close(start)
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatalf("round %d: concurrent transition failed: %v", round, err)
			}
		}

		var status, customer string
		if err := a.db.QueryRow(ctx, "SELECT status,customer_id FROM order_workflows WHERE order_id=$1", orderID).
			Scan(&status, &customer); err != nil {
			t.Fatal(err)
		}
		// Whatever the arrival order, the workflow ends at the furthest status
		// and keeps the customer from OrderPlaced.
		if status != "AWAITING_PAYMENT" || customer != "customer-1" {
			t.Fatalf("round %d: got status=%q customer=%q, want AWAITING_PAYMENT/customer-1", round, status, customer)
		}
	}
}
