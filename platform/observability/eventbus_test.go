package observability

import "testing"

func TestRecordDLQMessagePublished(t *testing.T) {
	before := DLQMessagesPublished()
	RecordDLQMessagePublished()
	if got := DLQMessagesPublished(); got != before+1 {
		t.Fatalf("DLQ published count = %d, want %d", got, before+1)
	}
}
