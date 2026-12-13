package main

import (
	"os"
	"strings"
)

// supportEmail is the address customers and shops write to (SUPPORT_EMAIL),
// or "" when none is configured. It is read per email: os.Getenv is cheap,
// and a changed setting takes effect without a restart.
func supportEmail() string {
	return strings.TrimSpace(os.Getenv("SUPPORT_EMAIL"))
}

// supportLine is the closing "write to us" sentence, or "" without an address.
func supportLine() string {
	if email := supportEmail(); email != "" {
		return "Për pyetje, na shkruaj te " + email + "."
	}
	return ""
}
