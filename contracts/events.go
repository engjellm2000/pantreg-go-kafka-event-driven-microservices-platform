// Package contracts contains versioned integration contracts shared by service
// build pipelines. Consumers must tolerate additive fields and unknown events.
package contracts

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"go.opentelemetry.io/otel/trace"
)

const (
	ProductPublished                       = "commerce.catalog.v1.ProductPublished"
	ProductUnpublished                     = "commerce.catalog.v1.ProductUnpublished"
	InventoryReservationMade               = "commerce.inventory.v1.ReservationMade"
	InventoryReservationFailed             = "commerce.inventory.v1.ReservationFailed"
	InventoryReservationExpired            = "commerce.inventory.v1.ReservationExpired"
	InventoryReservationConfirmed          = "commerce.inventory.v1.ReservationConfirmed"
	InventoryReservationConfirmationFailed = "commerce.inventory.v1.ReservationConfirmationFailed"
	OrderPlaced                            = "commerce.orders.v1.OrderPlaced"
	OrderCancelled                         = "commerce.orders.v1.OrderCancelled"
	OrderFailed                            = "commerce.orders.v1.OrderFailed"
	OrderPaid                              = "commerce.orders.v1.OrderPaid"
	OrderPaymentCompensationRequired       = "commerce.orders.v1.OrderPaymentCompensationRequired"
	// OrderConfirmed: payment is assured but not yet received (cash on
	// delivery). Fulfilment may ship; OrderPaid follows when money arrives.
	OrderConfirmed   = "commerce.orders.v1.OrderConfirmed"
	PaymentRequested = "commerce.payments.v1.PaymentRequested"
	PaymentCaptured  = "commerce.payments.v1.PaymentCaptured"
	// PaymentAuthorized: a payment method that settles later (cash on
	// delivery) was accepted for the order. No money has moved yet.
	PaymentAuthorized      = "commerce.payments.v1.PaymentAuthorized"
	PaymentRefundRequested = "commerce.payments.v1.PaymentRefundRequested"
	PaymentRefunded        = "commerce.payments.v1.PaymentRefunded"
	CheckoutStarted        = "commerce.checkout.v1.CheckoutStarted"
	CheckoutCompleted      = "commerce.checkout.v1.CheckoutCompleted"
	OrderProcessingStarted = "commerce.order-processing.v1.OrderProcessingStarted"
	OrderProcessingFailed  = "commerce.order-processing.v1.OrderProcessingFailed"
	FulfilmentCreated      = "commerce.fulfilment.v1.FulfilmentCreated"
	FulfilmentUpdated      = "commerce.fulfilment.v1.FulfilmentUpdated"
	// OrderDelivered: every shipment of the order has been delivered.
	OrderDelivered = "commerce.fulfilment.v1.OrderDelivered"
	// ReturnRequested: a customer asked to return a delivered order.
	ReturnRequested = "commerce.fulfilment.v1.ReturnRequested"
	// ReturnDecided: an operator approved or rejected a return request.
	ReturnDecided = "commerce.fulfilment.v1.ReturnDecided"
	// ReturnReceived: returned goods arrived back; a refund may be issued.
	ReturnReceived       = "commerce.fulfilment.v1.ReturnReceived"
	CartUpdated          = "commerce.cart.v1.CartUpdated"
	PricePublished       = "commerce.pricing.v1.PricePublished"
	QuoteCreated         = "commerce.pricing.v1.QuoteCreated"
	EmailRequested       = "commerce.notifications.v1.EmailRequested"
	InvoiceIssued        = "commerce.invoicing.v1.InvoiceIssued"
	SellerSubmitted      = "marketplace.sellers.v1.SellerSubmitted"
	SellerApproved       = "marketplace.sellers.v1.SellerApproved"
	SellerSuspended      = "marketplace.sellers.v1.SellerSuspended"
	ReviewSubmitted      = "commerce.reviews.v1.ReviewSubmitted"
	ReviewModerated      = "commerce.reviews.v1.ReviewModerated"
	CommissionCalculated = "commerce.commissions.v1.CommissionCalculated"
	// CommissionReversed claws back seller payable after a refund.
	CommissionReversed = "commerce.commissions.v1.CommissionReversed"
	SettlementCreated  = "commerce.settlements.v1.SettlementCreated"
	// SettlementUpdated: a payout was marked paid (with the bank reference) or cancelled.
	SettlementUpdated = "commerce.settlements.v1.SettlementUpdated"
	// SellerReinstated: a suspended shop was approved again; its listings return.
	SellerReinstated = "marketplace.sellers.v1.SellerReinstated"
	// SellerPayoutAccountChanged: the shop's bank account for payouts changed.
	SellerPayoutAccountChanged = "marketplace.sellers.v1.SellerPayoutAccountChanged"
	// AdminActionRecorded: a staff member changed something (the activity log).
	AdminActionRecorded      = "commerce.audit.v1.AdminActionRecorded"
	FraudAssessmentCompleted = "commerce.fraud.v1.AssessmentCompleted"
	// CustomerVerified: a new account confirmed its email address.
	CustomerVerified = "commerce.identity.v1.CustomerVerified"
	// CustomerPreferencesChanged: the account's "email me offers" consent.
	CustomerPreferencesChanged = "commerce.identity.v1.CustomerPreferencesChanged"
)

// Event is the envelope used on every Kafka topic. ID supports deduplication,
// Key is the aggregate identifier and preserves ordering inside a partition.
type Event[T any] struct {
	// ID is the immutable event identifier used for inbox deduplication.
	ID            string    `json:"id"`
	Type          string    `json:"type"`
	Version       int       `json:"version"`
	OccurredAt    time.Time `json:"occurredAt"`
	Producer      string    `json:"producer,omitempty"`
	AggregateType string    `json:"aggregateType,omitempty"`
	AggregateID   string    `json:"aggregateId,omitempty"`
	CorrelationID string    `json:"correlationId"`
	CausationID   string    `json:"causationId,omitempty"`
	// Traceparent is the W3C trace context of the span that produced the
	// event, so the consumer's span nests under it in the order's trace.
	Traceparent string `json:"traceparent,omitempty"`
	// Key is retained as the Kafka partition key. AggregateID is preferred for
	// new producers, but Key remains part of the wire contract for compatibility.
	Key  string `json:"key"`
	Data T      `json:"data"`
}

// Traceparent formats the span in ctx as a W3C traceparent header value, or
// returns "" when ctx carries no valid span.
func Traceparent(ctx context.Context) string {
	span := trace.SpanContextFromContext(ctx)
	if !span.IsValid() {
		return ""
	}
	return "00-" + span.TraceID().String() + "-" + span.SpanID().String() + "-" + span.TraceFlags().String()
}

func (e Event[T]) Validate() error {
	if e.ID == "" || e.Type == "" || e.Key == "" || e.CorrelationID == "" {
		return errors.New("event ID, type, key and correlation ID are required")
	}
	if e.Version != 1 || e.OccurredAt.IsZero() {
		return errors.New("event version must be 1 and occurredAt is required")
	}
	if e.AggregateID != "" && e.AggregateID != e.Key {
		return errors.New("aggregate ID must match Kafka key")
	}
	return nil
}

// NewEvent creates a fully populated v1 envelope. Keeping construction in one
// place prevents producers from accidentally omitting correlation or aggregate
// metadata, while callers can still use Event literals for legacy messages.
//
// ctx supplies the producing span, recorded as the event's traceparent.
func NewEvent[T any](ctx context.Context, eventType, producer, aggregateType, aggregateID, correlationID, causationID string, data T, occurredAt time.Time) Event[T] {
	return Event[T]{
		ID:            newEventID(),
		Type:          eventType,
		Version:       1,
		OccurredAt:    occurredAt,
		Producer:      producer,
		AggregateType: aggregateType,
		AggregateID:   aggregateID,
		CorrelationID: correlationID,
		CausationID:   causationID,
		Traceparent:   Traceparent(ctx),
		Key:           aggregateID,
		Data:          data,
	}
}

func newEventID() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		// crypto/rand failures are exceptionally rare; retaining a timestamp-based
		// fallback keeps construction total while callers can still override ID.
		return "event-" + time.Now().UTC().Format("20060102150405.000000000")
	}
	return hex.EncodeToString(raw[:])
}

type ProductPublishedData struct {
	ProductID                        string            `json:"productId"`
	SKU                              string            `json:"sku"`
	Name                             string            `json:"name"`
	BrandName                        string            `json:"brandName,omitempty"`
	Description                      string            `json:"description,omitempty"`
	Details                          map[string]string `json:"details,omitempty"`
	SourceURL                        string            `json:"sourceUrl,omitempty"`
	Category                         string            `json:"category,omitempty"`
	ImageURLs                        []string          `json:"imageUrls,omitempty"`
	EstimatedDeliveryMinBusinessDays *int              `json:"estimatedDeliveryMinBusinessDays,omitempty"`
	EstimatedDeliveryMaxBusinessDays *int              `json:"estimatedDeliveryMaxBusinessDays,omitempty"`
	PriceMinor                       int64             `json:"priceMinor"`
	// CompareAtPriceMinor is the struck-through "was" price, when set.
	CompareAtPriceMinor *int64 `json:"compareAtPriceMinor,omitempty"`
	Currency            string `json:"currency"`
	MerchantID          string `json:"merchantId"`
	MerchantName        string `json:"merchantName"`
	MerchantType        string `json:"merchantType"`
	// TaxCategory: STANDARD (18%), REDUCED (8%) or EXEMPT. Empty = STANDARD.
	TaxCategory string `json:"taxCategory,omitempty"`
}

type ProductUnpublishedData struct {
	ProductID string `json:"productId"`
}

type ReservationData struct {
	ReservationID  string   `json:"reservationId"`
	ReservationIDs []string `json:"reservationIds,omitempty"`
	OrderID        string   `json:"orderId"`
	ProductID      string   `json:"productId"`
	Quantity       int      `json:"quantity"`
	Reason         string   `json:"reason,omitempty"`
}

type OrderPlacedData struct {
	OrderID    string `json:"orderId"`
	CheckoutID string `json:"checkoutId,omitempty"`
	// QuoteID is the pricing quote the order was placed from; pricing links
	// the order to its coupon redemption with it.
	QuoteID       string              `json:"quoteId,omitempty"`
	CustomerID    string              `json:"customerId"`
	ProductID     string              `json:"productId"`
	Quantity      int                 `json:"quantity"`
	ReservationID string              `json:"reservationId"`
	TotalMinor    int64               `json:"totalMinor"`
	Currency      string              `json:"currency"`
	Lines         []OrderLineData     `json:"lines,omitempty"`
	Contact       ContactData         `json:"contact"`
	Delivery      DeliveryAddressData `json:"delivery"`
	Breakdown     *PriceBreakdownData `json:"breakdown,omitempty"`
}

// OrderLineData is the immutable product and price snapshot passed between
// order workflow services. The legacy single-line fields remain temporarily
// for backwards-compatible consumers during the migration.
type OrderLineData struct {
	ProductID      string `json:"productId"`
	Name           string `json:"name,omitempty"`
	Quantity       int    `json:"quantity"`
	UnitPriceMinor int64  `json:"unitPriceMinor"`
	MerchantID     string `json:"merchantId,omitempty"`
	MerchantName   string `json:"merchantName,omitempty"`
	MerchantType   string `json:"merchantType,omitempty"`
	// VATRateBps is the VAT rate in UnitPriceMinor; VATMinor the line's VAT
	// after its share of any (platform-funded) discount.
	VATRateBps    int64 `json:"vatRateBps,omitempty"`
	VATMinor      int64 `json:"vatMinor,omitempty"`
	DiscountMinor int64 `json:"discountMinor,omitempty"`
}

// ShippingLineData is a per-seller delivery charge (VAT-inclusive).
type ShippingLineData struct {
	MerchantID string `json:"merchantId"`
	FeeMinor   int64  `json:"feeMinor"`
	VATMinor   int64  `json:"vatMinor"`
}

// PriceBreakdownData explains TotalMinor: Subtotal + Shipping - Discount.
type PriceBreakdownData struct {
	SubtotalMinor int64              `json:"subtotalMinor"`
	ShippingMinor int64              `json:"shippingMinor"`
	DiscountMinor int64              `json:"discountMinor"`
	VATMinor      int64              `json:"vatMinor"`
	CouponCode    string             `json:"couponCode,omitempty"`
	Shipping      []ShippingLineData `json:"shipping,omitempty"`
}

// OrderCancelledData is emitted only after the orders service has atomically
// transitioned an order into the CANCELLED state. Consumers use it to release
// any active reservation and stop downstream work.
type OrderCancelledData struct {
	OrderID    string `json:"orderId"`
	CustomerID string `json:"customerId"`
	Reason     string `json:"reason"`
}

type OrderFailedData struct {
	OrderID    string `json:"orderId"`
	CustomerID string `json:"customerId"`
	Reason     string `json:"reason"`
}

type OrderPaidData struct {
	OrderID           string `json:"orderId"`
	CustomerID        string `json:"customerId"`
	PaymentID         string `json:"paymentId"`
	ProviderReference string `json:"providerReference"`
}

type OrderPaymentCompensationRequiredData struct {
	OrderID           string `json:"orderId"`
	PaymentID         string `json:"paymentId"`
	ProviderReference string `json:"providerReference"`
	Reason            string `json:"reason"`
}
type PaymentRequestedData struct {
	OrderID       string              `json:"orderId"`
	CheckoutID    string              `json:"checkoutId,omitempty"`
	CustomerID    string              `json:"customerId"`
	PaymentMethod string              `json:"paymentMethod,omitempty"`
	TotalMinor    int64               `json:"totalMinor"`
	Currency      string              `json:"currency"`
	Lines         []OrderLineData     `json:"lines,omitempty"`
	Contact       ContactData         `json:"contact"`
	Delivery      DeliveryAddressData `json:"delivery"`
}

type PaymentCapturedData struct {
	OrderID           string `json:"orderId"`
	PaymentID         string `json:"paymentId"`
	ProviderReference string `json:"providerReference"`
	// AmountMinor/Currency are what was actually collected. Orders verifies
	// them against the order total. Zero/empty only on events from before v1.1.
	AmountMinor int64  `json:"amountMinor,omitempty"`
	Currency    string `json:"currency,omitempty"`
}

type PaymentAuthorizedData struct {
	OrderID       string `json:"orderId"`
	PaymentID     string `json:"paymentId"`
	PaymentMethod string `json:"paymentMethod"`
	AmountMinor   int64  `json:"amountMinor"`
	Currency      string `json:"currency"`
}

type OrderConfirmedData struct {
	OrderID       string `json:"orderId"`
	CustomerID    string `json:"customerId"`
	PaymentMethod string `json:"paymentMethod"`
}

type PaymentRefundRequestedData struct {
	OrderID         string `json:"orderId"`
	PaymentID       string `json:"paymentId"`
	AmountMinor     int64  `json:"amountMinor"`
	Currency        string `json:"currency"`
	Reason          string `json:"reason"`
	RequestedByID   string `json:"requestedById"`
	RefundReference string `json:"refundReference,omitempty"`
}

type PaymentRefundedData struct {
	OrderID         string `json:"orderId"`
	PaymentID       string `json:"paymentId"`
	AmountMinor     int64  `json:"amountMinor"`
	Currency        string `json:"currency"`
	RefundReference string `json:"refundReference"`
	RemainingMinor  int64  `json:"remainingMinor"`
}

type CheckoutStartedData struct {
	CheckoutID    string              `json:"checkoutId"`
	CustomerID    string              `json:"customerId"`
	PaymentMethod string              `json:"paymentMethod,omitempty"`
	ProductID     string              `json:"productId"`
	Quantity      int                 `json:"quantity"`
	TotalMinor    int64               `json:"totalMinor"`
	Currency      string              `json:"currency"`
	QuoteID       string              `json:"quoteId"`
	Lines         []OrderLineData     `json:"lines,omitempty"`
	Contact       ContactData         `json:"contact"`
	Delivery      DeliveryAddressData `json:"delivery"`
	Breakdown     *PriceBreakdownData `json:"breakdown,omitempty"`
}

// ContactData and DeliveryAddressData are immutable checkout snapshots. They
// travel with the checkout workflow so fulfilment never depends on a mutable
// customer profile.
type ContactData struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Phone string `json:"phone"`
}

type DeliveryAddressData struct {
	Address    string `json:"address"`
	City       string `json:"city"`
	PostalCode string `json:"postalCode,omitempty"`
	Note       string `json:"note,omitempty"`
}

type CheckoutCompletedData struct {
	CheckoutID string `json:"checkoutId"`
	OrderID    string `json:"orderId"`
	CustomerID string `json:"customerId"`
	Status     string `json:"status"`
}

type OrderProcessingData struct {
	OrderID       string `json:"orderId"`
	CustomerID    string `json:"customerId"`
	Status        string `json:"status"`
	FailureReason string `json:"failureReason,omitempty"`
}

type FraudAssessmentData struct {
	OrderID       string   `json:"orderId"`
	Decision      string   `json:"decision"`
	Score         int      `json:"score"`
	ReasonCodes   []string `json:"reasonCodes,omitempty"`
	PolicyVersion string   `json:"policyVersion"`
}

// EmailRequestedData contains rendered, non-sensitive delivery metadata.
// Providers receive this through the notification service, never from clients.
// CustomerVerifiedData is published once per account, when its email is
// verified; pricing answers it with the first-order coupon.
type CustomerVerifiedData struct {
	CustomerID string `json:"customerId"`
	Email      string `json:"email"`
	// OffersOptIn: the account agreed at sign-up to receive offers by email.
	OffersOptIn bool `json:"offersOptIn"`
}

// CustomerPreferencesChanged is published whenever a verified account's
// consent to offer emails changes (and once at verification). Services that
// send offer emails keep the latest value by ChangedAt.
type CustomerPreferencesChangedData struct {
	CustomerID  string    `json:"customerId"`
	OffersOptIn bool      `json:"offersOptIn"`
	ChangedAt   time.Time `json:"changedAt"`
}

type EmailRequestedData struct {
	Recipient string `json:"recipient"`
	Subject   string `json:"subject"`
	Body      string `json:"body"`
}

type InvoiceIssuedData struct {
	InvoiceID     string `json:"invoiceId"`
	InvoiceNumber string `json:"invoiceNumber"`
	OrderID       string `json:"orderId"`
	CustomerID    string `json:"customerId"`
	Recipient     string `json:"recipient,omitempty"`
}

type FulfilmentData struct {
	FulfilmentID   string `json:"fulfilmentId"`
	OrderID        string `json:"orderId"`
	CustomerID     string `json:"customerId"`
	Status         string `json:"status"`
	Courier        string `json:"courier"`
	TrackingNumber string `json:"trackingNumber,omitempty"`
	City           string `json:"city,omitempty"`
	// SellerID and Lines identify the seller shipment; absent on events
	// published before shipments were split per seller.
	SellerID string          `json:"sellerId,omitempty"`
	Lines    []OrderLineData `json:"lines,omitempty"`
}

type OrderDeliveredData struct {
	OrderID    string `json:"orderId"`
	CustomerID string `json:"customerId"`
}

// ReturnStatusData describes a return request when it is opened
// (ReturnRequested, status REQUESTED) and decided (ReturnDecided, status
// APPROVED or REJECTED, with the operator's note for the customer).
type ReturnStatusData struct {
	ReturnID     string `json:"returnId"`
	OrderID      string `json:"orderId"`
	CustomerID   string `json:"customerId"`
	Status       string `json:"status"`
	Reason       string `json:"reason"`
	DecisionNote string `json:"decisionNote,omitempty"`
}

// ReturnReceivedData describes goods received back from a customer. Restock is
// the operator's decision that the items are resaleable.
type ReturnReceivedData struct {
	ReturnID   string          `json:"returnId"`
	OrderID    string          `json:"orderId"`
	CustomerID string          `json:"customerId"`
	Restock    bool            `json:"restock"`
	Lines      []OrderLineData `json:"lines"`
}

// SellerData is deliberately small: customer-facing catalogue data remains in
// Catalog, while Seller owns verification and tenant membership.
type SellerData struct {
	SellerID string `json:"sellerId"`
	OwnerID  string `json:"ownerId"`
	Name     string `json:"name"`
	// Seller-of-record details for invoices and seller notifications.
	LegalName       string `json:"legalName,omitempty"`
	TaxNumber       string `json:"taxNumber,omitempty"`
	BusinessAddress string `json:"businessAddress,omitempty"`
	ContactEmail    string `json:"contactEmail,omitempty"`
}

type ReviewData struct {
	ReviewID   string `json:"reviewId"`
	ProductID  string `json:"productId"`
	CustomerID string `json:"customerId"`
	Rating     int    `json:"rating"`
	Status     string `json:"status"`
}

type CommissionData struct {
	EntryID         string `json:"entryId"`
	OrderID         string `json:"orderId"`
	SellerID        string `json:"sellerId"`
	GrossMinor      int64  `json:"grossMinor"`
	CommissionMinor int64  `json:"commissionMinor"`
	PayableMinor    int64  `json:"payableMinor"`
	Currency        string `json:"currency"`
	RuleVersion     string `json:"ruleVersion"`
}

// CommissionReversalData reduces a seller's payable for one commission entry.
// ReversalID is unique per reversal and is the settlement ledger reference.
type CommissionReversalData struct {
	ReversalID  string `json:"reversalId"`
	EntryID     string `json:"entryId"`
	OrderID     string `json:"orderId"`
	SellerID    string `json:"sellerId"`
	AmountMinor int64  `json:"amountMinor"`
	Currency    string `json:"currency"`
	Reason      string `json:"reason"`
}

type SettlementData struct {
	BatchID     string `json:"batchId"`
	SellerID    string `json:"sellerId"`
	AmountMinor int64  `json:"amountMinor"`
	Currency    string `json:"currency"`
	Status      string `json:"status"`
	// BankReference is the transfer reference of a PAID payout.
	BankReference string `json:"bankReference,omitempty"`
	// Note is the reason a payout was cancelled.
	Note string `json:"note,omitempty"`
}

// SellerPayoutAccountData tells the shop its payout account changed; only the
// last four characters of the IBAN travel.
type SellerPayoutAccountData struct {
	SellerID     string `json:"sellerId"`
	StoreName    string `json:"storeName"`
	ContactEmail string `json:"contactEmail"`
	IBANLast4    string `json:"ibanLast4"`
}

// AdminActionData is one entry of the staff activity log. The actor comes
// from the gateway-verified principal of the request that made the change.
type AdminActionData struct {
	ActorID    string `json:"actorId"`
	ActorRole  string `json:"actorRole"`
	ActorEmail string `json:"actorEmail,omitempty"`
	Action     string `json:"action"`
	TargetType string `json:"targetType"`
	TargetID   string `json:"targetId"`
	Note       string `json:"note,omitempty"`
}
