package main

import (
	"strings"
	"testing"
)

func TestValidProfileImageURL(t *testing.T) {
	for _, test := range []struct {
		name string
		url  string
		ok   bool
	}{
		{name: "empty", url: "", ok: true},
		{name: "https image", url: "https://images.example.com/store.jpg", ok: true},
		{name: "http image", url: "http://images.example.com/store.jpg"},
		{name: "credentials", url: "https://user:pass@images.example.com/store.jpg"},
		{name: "missing host", url: "https:///store.jpg"},
		{name: "oversized", url: "https://example.com/" + strings.Repeat("a", 2048)},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := validProfileImageURL(test.url); got != test.ok {
				t.Fatalf("validProfileImageURL(%q) = %t, want %t", test.url, got, test.ok)
			}
		})
	}
}

func TestAdminModerationRequiresElevatedRole(t *testing.T) {
	for _, role := range []string{"", "CUSTOMER", "SELLER", "MANAGER"} {
		if adminModerationAllowed(role) {
			t.Fatalf("role %q unexpectedly allowed seller moderation", role)
		}
	}
}

func TestAdminModerationAllowsAdminRoles(t *testing.T) {
	for _, role := range []string{"ADMIN", "SUPER_ADMIN"} {
		if !adminModerationAllowed(role) {
			t.Fatalf("role %q could not moderate sellers", role)
		}
	}
}
