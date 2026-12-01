package main

import (
	"testing"
	"time"
)

func TestPercentile(t *testing.T) {
	values := []time.Duration{1, 2, 3, 4, 5}
	if got := percentile(values, 0.95); got != 5 {
		t.Fatalf("p95 = %d, want 5", got)
	}
}
