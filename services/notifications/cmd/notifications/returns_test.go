package main

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/ordertracking"
)

func TestReturnEmails(t *testing.T) {
	t.Setenv("APP_PUBLIC_URL", "https://shop.example")
	const secret = "0123456789abcdef0123456789abcdef-test"
	t.Setenv("ORDER_TRACKING_SECRET", secret)
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	guest := orderContact{CustomerID: "guest-abc"}
	account := orderContact{CustomerID: "customer-1"}
	data := contracts.ReturnStatusData{ReturnID: "r1", OrderID: "abcdef123456", Reason: "DAMAGED"}

	subject, text, ok := returnEmail(contracts.ReturnRequested, data, guest, now)
	if !ok || subject != "Kërkesa për kthim e porosisë #ABCDEF12 u mor | ShopClass" ||
		!strings.Contains(text, "Arsyeja: Artikulli është dëmtuar.") {
		t.Fatalf("requested: %q %q", subject, text)
	}
	// A guest can follow the request from the documents link.
	prefix := "Statusi i kërkesës: https://shop.example/orders/track?t="
	at := strings.Index(text, prefix)
	if at < 0 {
		t.Fatalf("guest request email has no documents link: %q", text)
	}
	token, err := url.QueryUnescape(text[at+len(prefix):])
	if err != nil {
		t.Fatal(err)
	}
	if orderID, ok := ordertracking.VerifyDocuments(secret, token, now); !ok || orderID != "abcdef123456" {
		t.Fatalf("guest link = %q %v", orderID, ok)
	}
	if _, text, _ := returnEmail(contracts.ReturnRequested, data, account, now); !strings.HasSuffix(text, "https://shop.example/account") {
		t.Fatalf("account customer request email = %q", text)
	}

	approved := data
	approved.Status, approved.DecisionNote = "APPROVED", " Dërgoje me Postex. "
	subject, text, ok = returnEmail(contracts.ReturnDecided, approved, account, now)
	if !ok || subject != "Kthimi i porosisë #ABCDEF12 u miratua | ShopClass" ||
		!strings.Contains(text, "Shënim nga ekipi: Dërgoje me Postex.\n") || !strings.Contains(text, "Rimbursimi kryhet pasi") {
		t.Fatalf("approved: %q %q", subject, text)
	}
	approved.DecisionNote = ""
	if _, text, _ := returnEmail(contracts.ReturnDecided, approved, account, now); strings.Contains(text, "Shënim") {
		t.Fatalf("approved without a note mentions one: %q", text)
	}

	rejected := data
	rejected.Status, rejected.DecisionNote = "REJECTED", "Produkti është përdorur."
	subject, text, ok = returnEmail(contracts.ReturnDecided, rejected, account, now)
	if !ok || subject != "Kërkesa për kthim e porosisë #ABCDEF12 u refuzua | ShopClass" ||
		!strings.Contains(text, "nuk u miratua") || !strings.Contains(text, "Shënim nga ekipi: Produkti është përdorur.") {
		t.Fatalf("rejected: %q %q", subject, text)
	}

	subject, text, ok = returnEmail(contracts.ReturnReceived, contracts.ReturnStatusData{OrderID: "abcdef123456"}, account, now)
	if !ok || subject != "Produkti i kthyer nga porosia #ABCDEF12 u pranua | ShopClass" || !strings.Contains(text, "Rimbursimi po përgatitet") {
		t.Fatalf("received: %q %q", subject, text)
	}

	// Unknown decisions and events send nothing.
	if _, _, ok := returnEmail(contracts.ReturnDecided, contracts.ReturnStatusData{OrderID: "o1", Status: "REQUESTED"}, account, now); ok {
		t.Fatal("a decision without an outcome sent an email")
	}
	if _, _, ok := returnEmail(contracts.OrderDelivered, data, account, now); ok {
		t.Fatal("an unrelated event sent an email")
	}
}
