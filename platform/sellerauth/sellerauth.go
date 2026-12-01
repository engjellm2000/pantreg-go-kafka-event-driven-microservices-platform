// Package sellerauth resolves the seller account of an authenticated user by
// calling the sellers service's internal endpoint. Services use it to scope
// seller-facing APIs (shipments, stock, earnings) to the caller's own store.
package sellerauth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"
)

// Seller is an approved seller account.
type Seller struct {
	ID   string `json:"sellerId"`
	Name string `json:"sellerName"`
}

var (
	// ErrNotSeller means the caller has no approved seller account.
	ErrNotSeller = errors.New("approved seller account required")
	// ErrUnavailable means the sellers service could not be reached.
	ErrUnavailable = errors.New("seller resolution unavailable")
)

var client = &http.Client{Timeout: 2 * time.Second}

// Resolve returns the approved seller owned by userID. It requires SELLERS_URL
// and AUTH_GATEWAY_SECRET (the internal service secret).
func Resolve(ctx context.Context, userID string) (Seller, error) {
	if strings.TrimSpace(userID) == "" {
		return Seller{}, ErrNotSeller
	}
	base, secret := os.Getenv("SELLERS_URL"), os.Getenv("AUTH_GATEWAY_SECRET")
	if base == "" || secret == "" {
		return Seller{}, ErrUnavailable
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/internal/seller/resolve", nil)
	if err != nil {
		return Seller{}, ErrUnavailable
	}
	request.Header.Set("X-Gateway-Auth", secret)
	request.Header.Set("X-User-ID", userID)
	response, err := client.Do(request)
	if err != nil {
		return Seller{}, ErrUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusForbidden || response.StatusCode == http.StatusNotFound {
		return Seller{}, ErrNotSeller
	}
	if response.StatusCode != http.StatusOK {
		return Seller{}, ErrUnavailable
	}
	var seller Seller
	if json.NewDecoder(response.Body).Decode(&seller) != nil || seller.ID == "" {
		return Seller{}, ErrNotSeller
	}
	return seller, nil
}
