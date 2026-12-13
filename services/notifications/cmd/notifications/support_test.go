package main

import (
	"strings"
	"testing"
	"time"

	"github.com/shopclass/commerce/contracts"
)

// The support address comes from SUPPORT_EMAIL; without one, emails say
// nothing about writing to support rather than naming a stale address.
func TestReturnEmailsUseSupportEmail(t *testing.T) {
	t.Setenv("APP_PUBLIC_URL", "https://shop.example")
	t.Setenv("ORDER_TRACKING_SECRET", "0123456789abcdef0123456789abcdef-test")
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	account := orderContact{CustomerID: "customer-1"}
	for _, status := range []string{"APPROVED", "REJECTED"} {
		data := contracts.ReturnStatusData{ReturnID: "r1", OrderID: "abcdef123456", Reason: "DAMAGED", Status: status}

		t.Setenv("SUPPORT_EMAIL", " ndihma@pantreg.example ")
		if _, text, _ := returnEmail(contracts.ReturnDecided, data, account, now); !strings.Contains(text, "Për pyetje, na shkruaj te ndihma@pantreg.example.") {
			t.Errorf("%s with SUPPORT_EMAIL lacks the support sentence:\n%s", status, text)
		}

		t.Setenv("SUPPORT_EMAIL", "")
		_, text, _ := returnEmail(contracts.ReturnDecided, data, account, now)
		if strings.Contains(text, "@") || strings.Contains(strings.ToLower(text), "shopclass") || strings.Contains(text, "\n\n\n") || strings.Contains(text, " \n") {
			t.Errorf("%s without SUPPORT_EMAIL names an address or leaves a gap:\n%q", status, text)
		}
	}

	shop := contracts.SellerPayoutAccountData{SellerID: "s1", StoreName: "Dyqani Ime", IBANLast4: "8906"}
	t.Setenv("SUPPORT_EMAIL", "ndihma@pantreg.example")
	if _, body := payoutAccountChangeEmail(shop); !strings.Contains(body, "na shkruaj menjëherë te ndihma@pantreg.example") {
		t.Errorf("payout account email lacks the support address:\n%s", body)
	}
	t.Setenv("SUPPORT_EMAIL", "")
	if _, body := payoutAccountChangeEmail(shop); strings.Contains(body, "@") || !strings.Contains(body, "na kontakto menjëherë") {
		t.Errorf("payout account email without SUPPORT_EMAIL:\n%s", body)
	}
}
