package audit

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/shopclass/commerce/contracts"
)

func staffRequest() *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/v1/admin/payouts/p1/paid", nil)
	r.Header.Set("X-Customer-ID", "user-7")
	r.Header.Set("X-Principal-Role", "FINANCE_AGENT")
	r.Header.Set("X-Customer-Email", "finance@pantreg.example")
	r.Header.Set("X-Correlation-ID", "corr-1")
	return r
}

func TestEventTakesActorFromVerifiedHeaders(t *testing.T) {
	now := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	event := Event(staffRequest(), "settlements", "payout.paid", "payout", "p1", "  TRX-123 ", now)
	if event.Type != contracts.AdminActionRecorded || event.Key != "p1" || event.AggregateType != "payout" {
		t.Fatalf("envelope = %+v", event)
	}
	if event.Producer != "settlements" || !event.OccurredAt.Equal(now) || event.CorrelationID != "corr-1" {
		t.Fatalf("metadata = %+v", event)
	}
	want := contracts.AdminActionData{ActorID: "user-7", ActorRole: "FINANCE_AGENT", ActorEmail: "finance@pantreg.example",
		Action: "payout.paid", TargetType: "payout", TargetID: "p1", Note: "TRX-123"}
	if event.Data != want {
		t.Fatalf("data = %+v, want %+v", event.Data, want)
	}
}

func TestEventTrimsLongNotes(t *testing.T) {
	event := Event(staffRequest(), "fraud", "fraud.deny", "order", "o1", strings.Repeat("ë", 600), time.Now())
	if got := utf8.RuneCountInString(event.Data.Note); got != 500 {
		t.Fatalf("note has %d runes, want 500", got)
	}
}

func TestAdminActionDataRoundTrips(t *testing.T) {
	raw, err := json.Marshal(Event(staffRequest(), "sellers", "seller.reinstate", "seller", "s1", "", time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	var decoded contracts.Event[contracts.AdminActionData]
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Data.Action != "seller.reinstate" || decoded.Data.ActorEmail != "finance@pantreg.example" {
		t.Fatalf("decoded = %+v", decoded.Data)
	}
	if strings.Contains(string(raw), `"note"`) {
		t.Fatalf("an empty note must be omitted: %s", raw)
	}
}
