package iban

import "testing"

func TestValid(t *testing.T) {
	for _, valid := range []string{
		"XK051212012345678906",
		"AL47212110090000000235698741",
		"DE89370400440532013000",
		"MK07250120000058984",
		"CH9300762011623852957",
		"NO9386011117947",
		"BE68539007547034",
	} {
		if !Valid(valid) {
			t.Errorf("Valid(%q) = false", valid)
		}
	}
	for _, invalid := range []string{
		"",
		"XK051212012345678907", // checksum
		"XK05121201234567890",  // Kosovo IBANs have 20 characters
		"ZZ391212012345678906", // unknown country, checksum correct
		"XKAB1212012345678906", // check digits must be digits
		"XK05-1212-0123-4567-8906",
		"X",
	} {
		if Valid(invalid) {
			t.Errorf("Valid(%q) = true", invalid)
		}
	}
}

func TestAcceptsSpacedLowerCaseInput(t *testing.T) {
	raw := " xk05 1212 0123 4567 8906 "
	if !Valid(raw) {
		t.Fatalf("Valid(%q) = false", raw)
	}
	if got := Normalize(raw); got != "XK051212012345678906" {
		t.Fatalf("Normalize = %q", got)
	}
}

func TestMaskAndLast4(t *testing.T) {
	if got := Last4("XK051212012345678906"); got != "8906" {
		t.Fatalf("Last4 = %q", got)
	}
	if got := Mask("XK051212012345678906"); got != "XK05 •••• •••• •••• 8906" {
		t.Fatalf("Mask = %q", got)
	}
	if got := Mask("NO9386011117947"); got != "NO93 •••• •••• 7947" {
		t.Fatalf("Mask = %q", got)
	}
}
