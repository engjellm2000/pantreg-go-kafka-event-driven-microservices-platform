package main

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Pricing rules (Kosovo marketplace):
//   - Listing prices are VAT-inclusive (gross). VAT is extracted per line at the
//     product's rate: STANDARD 18%, REDUCED 8%, EXEMPT 0%.
//   - Shipping is charged per seller shipment: PRICING_SHIPPING_FEE_MINOR,
//     waived when that seller's merchandise reaches
//     PRICING_FREE_SHIPPING_THRESHOLD_MINOR (0 disables the waiver). Shipping
//     is VAT-inclusive at the standard rate.
//   - Coupons are platform-funded: they reduce what the customer pays, not
//     what sellers are paid. The discount is allocated across lines in
//     proportion to their value so VAT is computed on the discounted amount.

const standardVATBps = 1800

// VATRateBps maps a catalog tax category to basis points.
func VATRateBps(category string) int64 {
	switch strings.ToUpper(category) {
	case "REDUCED":
		return 800
	case "EXEMPT":
		return 0
	default:
		return standardVATBps
	}
}

// vatOf extracts the VAT contained in a VAT-inclusive amount, rounded half-up.
func vatOf(grossMinor, rateBps int64) int64 {
	if grossMinor <= 0 || rateBps <= 0 {
		return 0
	}
	return (grossMinor*rateBps*2 + (10000 + rateBps)) / (2 * (10000 + rateBps))
}

type shippingRule struct {
	FeeMinor           int64
	FreeThresholdMinor int64
}

func shippingRuleFromEnv() shippingRule {
	return shippingRule{
		FeeMinor:           envMinor("PRICING_SHIPPING_FEE_MINOR"),
		FreeThresholdMinor: envMinor("PRICING_FREE_SHIPPING_THRESHOLD_MINOR"),
	}
}

func envMinor(key string) int64 {
	value, err := strconv.ParseInt(strings.TrimSpace(os.Getenv(key)), 10, 64)
	if err != nil || value < 0 {
		return 0
	}
	return value
}

type coupon struct {
	Code             string     `json:"code"`
	PercentBps       int64      `json:"percentBps,omitempty"`
	AmountMinor      int64      `json:"amountMinor,omitempty"`
	Currency         string     `json:"currency,omitempty"`
	MinSubtotalMinor int64      `json:"minSubtotalMinor"`
	StartsAt         *time.Time `json:"startsAt,omitempty"`
	EndsAt           *time.Time `json:"endsAt,omitempty"`
	MaxRedemptions   *int64     `json:"maxRedemptions,omitempty"`
	// MaxPerCustomer limits how many standing uses one customer may have; a
	// use returned by a failed or cancelled order does not count.
	MaxPerCustomer *int64 `json:"maxPerCustomer,omitempty"`
	Redemptions    int64  `json:"redemptions"`
	Active         bool   `json:"active"`
	// OwnerCustomerID, when set, is the only customer who may apply the coupon
	// (the first-order coupon).
	OwnerCustomerID string `json:"ownerCustomerId,omitempty"`
}

var errCouponNotApplicable = errors.New("coupon is not valid for this order")

// errCouponUsedByCustomer: the customer has reached the per-customer limit.
var errCouponUsedByCustomer = errors.New("you have already used this coupon")

// errCouponNeedsAccount: a per-customer limit needs a signed-in customer.
var errCouponNeedsAccount = errors.New("sign in to use this coupon")

// customerLimitReached reports whether a customer with this many standing
// uses may not redeem the coupon again.
func (c coupon) customerLimitReached(standingUses int64) bool {
	return c.MaxPerCustomer != nil && standingUses >= *c.MaxPerCustomer
}

// discountFor returns the coupon discount on a merchandise subtotal.
func (c coupon) discountFor(subtotal int64, currency string, now time.Time) (int64, error) {
	if !c.Active || (c.StartsAt != nil && now.Before(*c.StartsAt)) || (c.EndsAt != nil && !now.Before(*c.EndsAt)) {
		return 0, errCouponNotApplicable
	}
	if c.MaxRedemptions != nil && c.Redemptions >= *c.MaxRedemptions {
		return 0, errCouponNotApplicable
	}
	if subtotal < c.MinSubtotalMinor {
		return 0, fmt.Errorf("%w: minimum order not reached", errCouponNotApplicable)
	}
	var discount int64
	switch {
	case c.PercentBps > 0:
		discount = subtotal * c.PercentBps / 10000
	case c.AmountMinor > 0:
		if !strings.EqualFold(c.Currency, currency) {
			return 0, fmt.Errorf("%w: currency differs", errCouponNotApplicable)
		}
		discount = c.AmountMinor
	}
	if discount > subtotal {
		discount = subtotal
	}
	return discount, nil
}

type shippingLine struct {
	MerchantID string `json:"merchantId"`
	FeeMinor   int64  `json:"feeMinor"`
	VATMinor   int64  `json:"vatMinor"`
}

type totals struct {
	SubtotalMinor int64          `json:"subtotalMinor"`
	ShippingMinor int64          `json:"shippingMinor"`
	DiscountMinor int64          `json:"discountMinor"`
	VATMinor      int64          `json:"vatMinor"`
	TotalMinor    int64          `json:"totalMinor"`
	Shipping      []shippingLine `json:"shipping"`
}

// applyTotals fills each line's VAT and returns the quote totals. lines must
// already carry UnitMinor, LineMinor, VATRateBps and MerchantID.
func applyTotals(lines []quoteLine, rule shippingRule, discount int64) totals {
	var t totals
	merchandiseBySeller := map[string]int64{}
	for _, line := range lines {
		t.SubtotalMinor += line.LineMinor
		merchandiseBySeller[line.MerchantID] += line.LineMinor
	}
	if discount > t.SubtotalMinor {
		discount = t.SubtotalMinor
	}
	t.DiscountMinor = discount
	// Allocate the discount proportionally; the last line absorbs rounding.
	remaining := discount
	for i := range lines {
		share := int64(0)
		if t.SubtotalMinor > 0 {
			share = discount * lines[i].LineMinor / t.SubtotalMinor
		}
		if i == len(lines)-1 {
			share = remaining
		}
		remaining -= share
		lines[i].DiscountMinor = share
		lines[i].VATMinor = vatOf(lines[i].LineMinor-share, lines[i].VATRateBps)
		t.VATMinor += lines[i].VATMinor
	}
	sellers := make([]string, 0, len(merchandiseBySeller))
	for seller := range merchandiseBySeller {
		sellers = append(sellers, seller)
	}
	sort.Strings(sellers)
	for _, seller := range sellers {
		fee := rule.FeeMinor
		if rule.FreeThresholdMinor > 0 && merchandiseBySeller[seller] >= rule.FreeThresholdMinor {
			fee = 0
		}
		if fee == 0 {
			continue
		}
		line := shippingLine{MerchantID: seller, FeeMinor: fee, VATMinor: vatOf(fee, standardVATBps)}
		t.Shipping = append(t.Shipping, line)
		t.ShippingMinor += fee
		t.VATMinor += line.VATMinor
	}
	if t.Shipping == nil {
		t.Shipping = []shippingLine{}
	}
	t.TotalMinor = t.SubtotalMinor + t.ShippingMinor - t.DiscountMinor
	return t
}

// normalizedCouponCode upper-cases and validates a coupon code.
func normalizedCouponCode(code string) (string, bool) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return "", true
	}
	if len(code) > 40 {
		return "", false
	}
	for _, char := range code {
		if !((char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '-' || char == '_') {
			return "", false
		}
	}
	return code, true
}
