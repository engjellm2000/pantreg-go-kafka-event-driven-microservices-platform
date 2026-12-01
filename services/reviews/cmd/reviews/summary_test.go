package main

import (
	"slices"
	"strings"
	"testing"
)

func TestSummaryProductIDs(t *testing.T) {
	ids, err := summaryProductIDs([]string{"a, b,,a", "c"})
	if err != nil || !slices.Equal(ids, []string{"a", "b", "c"}) {
		t.Fatalf("got %v %v, want [a b c]", ids, err)
	}
	if _, err := summaryProductIDs([]string{strings.Repeat("x", 161)}); err == nil {
		t.Fatal("over-long product ID accepted")
	}
	many := make([]string, maxSummaryProducts+1)
	for i := range many {
		many[i] = "p" + strings.Repeat("x", i%5) + string(rune('a'+i%26)) + strings.Repeat("y", i/26)
	}
	if _, err := summaryProductIDs([]string{strings.Join(many, ",")}); err == nil {
		t.Fatal("more than the maximum number of product IDs accepted")
	}
}
