package main

import (
	"os"
	"regexp"
	"slices"
	"testing"
)

// The demo stock list must name exactly the products of the catalog's demo seed.
func TestDemoStockMatchesTheDemoCatalogue(t *testing.T) {
	seed, err := os.ReadFile("../../../catalog/cmd/catalog/seed/demo_catalog.sql")
	if err != nil {
		t.Fatal(err)
	}
	var seeded []string
	for _, insert := range regexp.MustCompile(`(?s)INSERT INTO products\([^)]*\)\s*VALUES(.*?);\r?\n`).FindAllSubmatch(seed, -1) {
		for _, row := range regexp.MustCompile(`(?m)^\s*\('([^']+)'`).FindAllSubmatch(insert[1], -1) {
			seeded = append(seeded, string(row[1]))
		}
	}
	ours := slices.Clone(demoProductIDs)
	slices.Sort(seeded)
	slices.Sort(ours)
	if len(seeded) == 0 || !slices.Equal(seeded, ours) {
		t.Fatalf("demoProductIDs differ from the catalog demo seed:\nseed: %v\nours: %v", seeded, ours)
	}
}
