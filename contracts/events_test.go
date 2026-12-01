package contracts

import (
	"context"
	"testing"
	"time"
)

func TestEventValidation(t *testing.T) {
	event := Event[ProductPublishedData]{ID: "e1", Type: ProductPublished, Version: 1, OccurredAt: time.Now(), CorrelationID: "c1", Key: "p1"}
	if err := event.Validate(); err != nil {
		t.Fatalf("valid event rejected: %v", err)
	}
	event.Key = ""
	if err := event.Validate(); err == nil {
		t.Fatal("invalid event accepted")
	}
}

func TestNewEventPopulatesKafkaMetadata(t *testing.T) {
	event := NewEvent(context.Background(), ProductPublished, "catalog", "product", "p1", "c1", "", ProductPublishedData{ProductID: "p1"}, time.Now())
	if event.ID == "" || event.Key != "p1" || event.AggregateID != "p1" || event.Producer != "catalog" {
		t.Fatalf("event metadata not populated: %+v", event)
	}
	if err := event.Validate(); err != nil {
		t.Fatalf("new event rejected: %v", err)
	}
}

func TestEventRejectsMismatchedAggregateKey(t *testing.T) {
	event := Event[ProductPublishedData]{ID: "e1", Type: ProductPublished, Version: 1, OccurredAt: time.Now(), CorrelationID: "c1", Key: "p1", AggregateID: "p2"}
	if err := event.Validate(); err == nil {
		t.Fatal("mismatched aggregate key accepted")
	}
}

func TestOrderPlacedRetainsFulfilmentSnapshot(t *testing.T) {
	event := NewEvent(context.Background(), OrderPlaced, "orders", "order", "order-1", "c1", "", OrderPlacedData{
		OrderID:    "order-1",
		CustomerID: "customer-1",
		Delivery: DeliveryAddressData{
			Address:    "Rruga Dëshmorët",
			City:       "Prishtinë",
			PostalCode: "10000",
		},
	}, time.Now())
	if event.Data.Delivery.City != "Prishtinë" || event.Data.Delivery.PostalCode != "10000" {
		t.Fatalf("delivery snapshot was not retained: %+v", event.Data.Delivery)
	}
}
