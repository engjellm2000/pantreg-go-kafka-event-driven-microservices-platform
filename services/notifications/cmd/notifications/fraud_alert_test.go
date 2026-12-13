package main

import (
	"strings"
	"testing"

	"github.com/shopclass/commerce/contracts"
)

// The fraud alert takes staff straight to the review screen.
func TestFraudAlertLinksToReviewScreen(t *testing.T) {
	subject, body := fraudAlertEmail(contracts.FraudAssessmentData{
		OrderID: "ab12cd34ef567890", Decision: "REVIEW", Score: 60,
		ReasonCodes: []string{"CUSTOMER_ORDER_VELOCITY"},
	}, "https://pantreg.example/")
	if !strings.Contains(subject, shortOrder("ab12cd34ef567890")) {
		t.Fatalf("subject %q does not name the order", subject)
	}
	for _, want := range []string{"https://pantreg.example/admin/fraud", "60", "CUSTOMER_ORDER_VELOCITY"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body does not contain %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "pantreg.example//") {
		t.Fatalf("doubled slash in link:\n%s", body)
	}
}
