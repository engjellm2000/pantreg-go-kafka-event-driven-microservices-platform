package main

import "testing"

func TestNextWorkflowStatusDoesNotRegress(t *testing.T) {
	tests := []struct {
		current  string
		incoming string
		want     string
	}{
		{"", "READY_FOR_FULFILMENT", "READY_FOR_FULFILMENT"},
		{"READY_FOR_FULFILMENT", "PROCESSING", "READY_FOR_FULFILMENT"},
		{"READY_FOR_FULFILMENT", "AWAITING_PAYMENT", "READY_FOR_FULFILMENT"},
		{"CANCELLED", "READY_FOR_FULFILMENT", "CANCELLED"},
		{"FAILED", "READY_FOR_FULFILMENT", "FAILED"},
		{"PROCESSING", "AWAITING_PAYMENT", "AWAITING_PAYMENT"},
		{"AWAITING_PAYMENT", "FAILED", "FAILED"},
		{"FAILED", "REFUND_REQUIRED", "REFUND_REQUIRED"},
		{"CANCELLED", "REFUND_REQUIRED", "REFUND_REQUIRED"},
		{"REFUND_REQUIRED", "CANCELLED", "REFUND_REQUIRED"},
	}
	for _, test := range tests {
		if got := nextWorkflowStatus(test.current, test.incoming); got != test.want {
			t.Errorf("nextWorkflowStatus(%q, %q) = %q; want %q",
				test.current, test.incoming, got, test.want)
		}
	}
}
