package main

import (
	"strings"
	"testing"
	"time"
)

func TestWelcomeCodeAndEmail(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		code, err := welcomeCode()
		if err != nil || !strings.HasPrefix(code, "MIRESEVINI-") || len(code) != len("MIRESEVINI-")+6 ||
			strings.ContainsAny(code[len("MIRESEVINI-"):], "0O1I") {
			t.Fatalf("welcomeCode() = %q, %v", code, err)
		}
		seen[code] = true
	}
	if len(seen) < 45 {
		t.Fatalf("codes repeat too often: %d distinct of 50", len(seen))
	}
	subject, body := welcomeEmail("MIRESEVINI-ABC234", time.Date(2027, 1, 2, 23, 30, 0, 0, time.UTC), "https://pantreg.example/")
	if !strings.Contains(subject, "5 €") || !strings.Contains(body, "MIRESEVINI-ABC234") ||
		!strings.Contains(body, "30 €") || !strings.Contains(body, "03.01.2027") || !strings.HasSuffix(body, "https://pantreg.example/account#emailat") {
		t.Fatalf("email = %q / %q (expiry shown in Kosovo time)", subject, body)
	}
}
