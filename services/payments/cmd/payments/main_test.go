package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestPaymentRetentionIntervals(t *testing.T) {
	if providerNotificationRetention != 30*24*time.Hour {
		t.Fatalf("provider notification retention = %s", providerNotificationRetention)
	}
	if publishedOutboxRetention != 7*24*time.Hour {
		t.Fatalf("published outbox retention = %s", publishedOutboxRetention)
	}
}

func TestRefundTransactionContextIsBounded(t *testing.T) {
	ctx, cancel := boundedTransactionContext(context.Background())
	defer cancel()
	deadline, ok := ctx.Deadline()
	remaining := time.Until(deadline)
	if !ok || remaining <= 0 || remaining > refundTransactionTimeout {
		t.Fatalf("refund transaction deadline remaining = %s, has deadline = %v", remaining, ok)
	}
}

func TestProviderNotificationKeySeparatesFields(t *testing.T) {
	if got := providerNotificationKey("capture", "order-1", "transaction-2"); got != "capture:order-1:transaction-2" {
		t.Fatalf("providerNotificationKey = %q", got)
	}
}

func TestVerifySignature(t *testing.T) {
	secret, orderID, reference := "test-secret", "order-1", "provider-1"
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(orderID + "." + reference))
	signature := fmt.Sprintf("%x", mac.Sum(nil))
	if !verifySignature(secret, orderID, reference, signature) {
		t.Fatal("valid signature was rejected")
	}
	if verifySignature(secret, orderID, reference, "invalid") {
		t.Fatal("invalid signature was accepted")
	}
	if verifySignature(secret, orderID, "different-reference", signature) {
		t.Fatal("signature was accepted for a different payload")
	}
}

func TestCaptureDecisionIsIdempotentAndRejectsConflictingReference(t *testing.T) {
	tests := []struct {
		status             string
		providerState      string
		orderClosed        bool
		stored             string
		incoming           string
		apply              bool
		duplicate          bool
		compensationNeeded bool
	}{
		{status: "PENDING", incoming: "provider-1", apply: true},
		{status: "PENDING", orderClosed: true, incoming: "provider-1", apply: true, compensationNeeded: true},
		{status: "FAILED", orderClosed: true, incoming: "provider-1", apply: true, compensationNeeded: true},
		{status: "CAPTURED", providerState: "CAPTURED", stored: "provider-1", incoming: "provider-1", duplicate: true},
		{status: "CAPTURED", providerState: "REFUND_REQUIRED", stored: "provider-1", incoming: "provider-1", duplicate: true, compensationNeeded: true},
		{status: "CAPTURED", stored: "provider-1", incoming: "provider-2"},
		{status: "FAILED", incoming: "provider-1"},
	}

	for _, test := range tests {
		apply, duplicate, compensation := captureDecision(
			test.status, test.providerState, test.orderClosed, test.stored, test.incoming)
		if apply != test.apply || duplicate != test.duplicate || compensation != test.compensationNeeded {
			t.Errorf("captureDecision(%q, %q, %v, %q, %q) = %v, %v, %v; want %v, %v, %v",
				test.status, test.providerState, test.orderClosed, test.stored, test.incoming,
				apply, duplicate, compensation, test.apply, test.duplicate, test.compensationNeeded)
		}
	}
}

func TestNormalizedPaymentMethod(t *testing.T) {
	tests := map[string]string{
		"":                "COD",
		"cod":             "COD",
		"Raiffeisen":      "RAIFFEISEN",
		"INSTALLMENT_NLB": "INSTALLMENT_NLB",
		"bitcoin":         "",
	}
	for input, want := range tests {
		if got := normalizedPaymentMethod(input); got != want {
			t.Errorf("normalizedPaymentMethod(%q) = %q; want %q", input, got, want)
		}
	}
}

func TestRaiAcceptOrderFailureState(t *testing.T) {
	tests := []struct {
		name         string
		err          error
		orderState   string
		sessionState string
	}{
		{"definitive rejection", &raiAcceptAPIError{status: 400}, "NOT_STARTED", "ORDER_CREATED"},
		{"provider server error", &raiAcceptAPIError{status: 500, ambiguous: true}, "UNCERTAIN", "UNCERTAIN"},
		{"transport failure", errors.New("connection timed out"), "UNCERTAIN", "UNCERTAIN"},
	}
	for _, test := range tests {
		if got := raiAcceptOrderFailureState(test.err); got != test.orderState {
			t.Errorf("%s: raiAcceptOrderFailureState() = %q; want %q", test.name, got, test.orderState)
		}
		if got := raiAcceptSessionFailureState(test.err); got != test.sessionState {
			t.Errorf("%s: raiAcceptSessionFailureState() = %q; want %q", test.name, got, test.sessionState)
		}
	}
}

func TestRaiAcceptRefundFailureState(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"definitive rejection", &raiAcceptAPIError{status: 422}, "FAILED"},
		{"provider server error", &raiAcceptAPIError{status: 500, ambiguous: true}, "UNCERTAIN"},
		{"transport failure", errors.New("connection timed out"), "UNCERTAIN"},
	}
	for _, test := range tests {
		if got := raiAcceptRefundFailureState(test.err); got != test.want {
			t.Errorf("%s: raiAcceptRefundFailureState() = %q; want %q", test.name, got, test.want)
		}
	}
}

func TestCaptureDecisionAcceptsAuthorizedCashOnDelivery(t *testing.T) {
	apply, duplicate, compensation := captureDecision("AUTHORIZED", "COD_AWAITING_DELIVERY", false, "", "COD-ship-1")
	if !apply || duplicate || compensation {
		t.Fatalf("authorized COD capture = apply %v duplicate %v compensation %v; want apply only", apply, duplicate, compensation)
	}
	apply, _, compensation = captureDecision("AUTHORIZED", "COD_AWAITING_DELIVERY", true, "", "COD-ship-1")
	if !apply || !compensation {
		t.Fatal("capture of a closed COD order must require compensation")
	}
}
