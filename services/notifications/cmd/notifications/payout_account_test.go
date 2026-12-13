package main

import (
	"strings"
	"testing"

	"github.com/shopclass/commerce/contracts"
)

func TestPayoutAccountChangeEmail(t *testing.T) {
	t.Setenv("APP_PUBLIC_URL", "https://shop.example/")
	subject, body := payoutAccountChangeEmail(contracts.SellerPayoutAccountData{
		SellerID: "s1", StoreName: "Dyqani Ime", ContactEmail: "shop@example.com", IBANLast4: "8906"})
	if subject != "Llogaria bankare e dyqanit u ndryshua | Pantreg" {
		t.Fatalf("subject = %q", subject)
	}
	for _, want := range []string{"Dyqani Ime", "8906", "Nëse nuk e bëre ti këtë ndryshim", "https://shop.example/seller"} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q:\n%s", want, body)
		}
	}
}
