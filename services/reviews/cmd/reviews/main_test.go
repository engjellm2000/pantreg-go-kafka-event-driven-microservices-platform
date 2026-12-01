package main

import (
	"strings"
	"testing"
)

func TestValidReviewRequest(t *testing.T) {
	valid := reviewRequest{ProductID: "product-1", Rating: 5, Body: "Shumë i mirë."}
	if !validReviewRequest(valid) {
		t.Fatal("valid review was rejected")
	}
	tests := []reviewRequest{
		{ProductID: "  ", Rating: 5, Body: "Të paktën dy karaktere"},
		{ProductID: strings.Repeat("x", 161), Rating: 5, Body: "Vlerësim"},
		{ProductID: "product-1", Rating: 0, Body: "Vlerësim"},
		{ProductID: "product-1", Rating: 6, Body: "Vlerësim"},
		{ProductID: "product-1", Rating: 5, Body: "  "},
		{ProductID: "product-1", Rating: 5, Body: "x"},
		{ProductID: "product-1", Rating: 5, Body: strings.Repeat("x", 2001)},
	}
	for _, test := range tests {
		if validReviewRequest(test) {
			t.Errorf("invalid review was accepted (product length %d, rating %d, body length %d)",
				len(test.ProductID), test.Rating, len(test.Body))
		}
	}
}
