package main

import (
	"testing"
	"time"
)

func TestSplitReversalPrefersPendingFunds(t *testing.T) {
	tests := []struct{ amount, pending, wantPending, wantAvailable int64 }{
		{500, 900, 500, 0},
		{500, 200, 200, 300},
		{500, 0, 0, 500},
		{500, -10, 0, 500},
	}
	for _, test := range tests {
		gotPending, gotAvailable := splitReversal(test.amount, test.pending)
		if gotPending != test.wantPending || gotAvailable != test.wantAvailable {
			t.Errorf("splitReversal(%d,%d) = %d,%d; want %d,%d", test.amount, test.pending,
				gotPending, gotAvailable, test.wantPending, test.wantAvailable)
		}
	}
}

func TestHoldPeriodDefaultsAndBounds(t *testing.T) {
	t.Setenv("SETTLEMENT_HOLD_DAYS", "")
	if got := holdPeriod(); got != 14*24*time.Hour {
		t.Fatalf("default hold = %s", got)
	}
	t.Setenv("SETTLEMENT_HOLD_DAYS", "0")
	if got := holdPeriod(); got != 0 {
		t.Fatalf("zero hold = %s", got)
	}
	t.Setenv("SETTLEMENT_HOLD_DAYS", "-3")
	if got := holdPeriod(); got != 14*24*time.Hour {
		t.Fatalf("invalid hold = %s", got)
	}
}
