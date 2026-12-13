package main

import (
	"strings"
	"testing"
)

func TestPriceDropThresholdAndEmail(t *testing.T) {
	for _, test := range []struct {
		reference, price int64
		want             bool
	}{
		{10000, 9000, true}, {10000, 9001, false}, {10000, 5000, true}, {10000, 10000, false}, {0, 100, false},
	} {
		if got := isPriceDrop(test.reference, test.price); got != test.want {
			t.Errorf("isPriceDrop(%d, %d) = %v, want %v", test.reference, test.price, got, test.want)
		}
	}
	if got := formatMoney(123456, "EUR"); got != "1.234,56 €" {
		t.Fatalf("formatMoney = %q", got)
	}
	subject, body := priceDropEmail("tv 55", "Televizor", 40000, 32900, "EUR", "https://pantreg.example/")
	if subject != "Çmimi ra: Televizor tani 329,00 € | Pantreg" ||
		!strings.Contains(body, "kushtonte 400,00 € dhe tani kushton 329,00 € (−17%)") ||
		!strings.Contains(body, "https://pantreg.example/products/tv%2055") ||
		!strings.Contains(body, "https://pantreg.example/account#te-ruajtura") {
		t.Fatalf("email = %q / %q", subject, body)
	}
	if verifiedEmail(" a@b.al ") != "a@b.al" || verifiedEmail("Name <a@b.al>") != "" || verifiedEmail("") != "" {
		t.Fatal("verifiedEmail accepted something other than a bare address")
	}
}

func TestSavedCartValidationAndReminderEmail(t *testing.T) {
	lines, ok := normalizeSavedCart([]savedCartLine{{ProductID: " tv ", Name: " Televizor\n55 ", Quantity: 2}})
	if !ok || lines[0].ProductID != "tv" || lines[0].Name != "Televizor 55" {
		t.Fatalf("normalizeSavedCart = %+v, %v", lines, ok)
	}
	for _, bad := range [][]savedCartLine{
		{{ProductID: "tv", Quantity: 0}},
		{{ProductID: "tv", Quantity: 100}},
		{{ProductID: "", Quantity: 1}},
		{{ProductID: "tv", Quantity: 1}, {ProductID: "tv", Quantity: 1}},
	} {
		if _, ok := normalizeSavedCart(bad); ok {
			t.Fatalf("normalizeSavedCart accepted %+v", bad)
		}
	}
	subject, body := cartReminderEmail(
		[]savedCartLine{{ProductID: "tv", Name: "Old name", Quantity: 2}, {ProductID: "mug", Name: "Filxhan", Quantity: 1}},
		map[string]productPrice{"tv": {Name: "Televizor", PriceMinor: 32900, Currency: "EUR"}},
		"https://pantreg.example/")
	if !strings.Contains(subject, "shportë") ||
		!strings.Contains(body, "• Televizor × 2 — 658,00 €") || !strings.Contains(body, "• Filxhan × 1\n") ||
		!strings.Contains(body, "https://pantreg.example/products/tv") || !strings.Contains(body, "https://pantreg.example/cart") {
		t.Fatalf("reminder = %q / %q", subject, body)
	}
}

func TestOfferEmailsCarryTheStopLink(t *testing.T) {
	_, drop := priceDropEmail("tv", "TV", 10000, 8000, "EUR", "https://pantreg.example")
	_, reminder := cartReminderEmail([]savedCartLine{{ProductID: "tv", Name: "TV", Quantity: 1}}, nil, "https://pantreg.example")
	for _, body := range []string{drop, reminder} {
		if !strings.HasSuffix(body, "https://pantreg.example/account#emailat") || strings.Contains(body, "\n\n\n") {
			t.Fatalf("offer email without the stop link at the end: %q", body)
		}
	}
}
