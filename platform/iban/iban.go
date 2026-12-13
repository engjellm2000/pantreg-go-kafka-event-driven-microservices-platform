// Package iban validates and masks International Bank Account Numbers.
// The storefront has the same rules in web/app/iban.ts.
package iban

import (
	"strings"
	"unicode"
)

// lengths is each country's IBAN length from the SWIFT IBAN registry.
var lengths = map[string]int{
	"AD": 24, "AE": 23, "AL": 28, "AT": 20, "AZ": 28, "BA": 20, "BE": 16, "BG": 22, "BH": 22, "BI": 27,
	"BR": 29, "BY": 28, "CH": 21, "CR": 22, "CY": 28, "CZ": 24, "DE": 22, "DJ": 27, "DK": 18, "DO": 28,
	"EE": 20, "EG": 29, "ES": 24, "FI": 18, "FK": 18, "FO": 18, "FR": 27, "GB": 22, "GE": 22, "GI": 23,
	"GL": 18, "GR": 27, "GT": 28, "HN": 28, "HR": 21, "HU": 28, "IE": 22, "IL": 23, "IQ": 23, "IS": 26,
	"IT": 27, "JO": 30, "KW": 30, "KZ": 20, "LB": 28, "LC": 32, "LI": 21, "LT": 20, "LU": 20, "LV": 21,
	"LY": 25, "MC": 27, "MD": 24, "ME": 22, "MK": 19, "MN": 20, "MR": 27, "MT": 31, "MU": 30, "NI": 28,
	"NL": 18, "NO": 15, "OM": 23, "PK": 24, "PL": 28, "PS": 29, "PT": 25, "QA": 29, "RO": 24, "RS": 22,
	"RU": 33, "SA": 24, "SC": 31, "SD": 18, "SE": 24, "SI": 19, "SK": 24, "SM": 27, "SO": 23, "ST": 25,
	"SV": 28, "TL": 23, "TN": 24, "TR": 26, "UA": 29, "VA": 22, "VG": 24, "XK": 20, "YE": 30,
}

// Normalize removes whitespace (including non-breaking spaces) and upper-cases.
func Normalize(raw string) string {
	return strings.ToUpper(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, raw))
}

// Valid reports whether raw, once normalized, is an IBAN of a registered
// country with the right length and a correct mod-97 checksum.
func Valid(raw string) bool {
	value := Normalize(raw)
	if len(value) < 5 || lengths[value[:2]] != len(value) {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		isLetter, isDigit := c >= 'A' && c <= 'Z', c >= '0' && c <= '9'
		if (i < 2 && !isLetter) || (i >= 2 && i < 4 && !isDigit) || (!isLetter && !isDigit) {
			return false
		}
	}
	remainder := 0
	for _, c := range value[4:] + value[:4] {
		if c >= 'A' {
			remainder = (remainder*100 + int(c-'A'+10)) % 97
		} else {
			remainder = (remainder*10 + int(c-'0')) % 97
		}
	}
	return remainder == 1
}

// Last4 returns the last four characters of a normalized IBAN.
func Last4(normalized string) string {
	if len(normalized) <= 4 {
		return normalized
	}
	return normalized[len(normalized)-4:]
}

// Mask shows the country, check digits and last four characters only.
func Mask(normalized string) string {
	if len(normalized) <= 8 {
		return normalized
	}
	hidden := len(normalized) - 8
	groups := make([]string, 0, hidden/4+3)
	groups = append(groups, normalized[:4])
	for range (hidden + 3) / 4 {
		groups = append(groups, "••••")
	}
	return strings.Join(append(groups, Last4(normalized)), " ")
}
