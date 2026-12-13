// Package audit records staff actions for the activity log. A service calls
// Record inside the transaction that makes the change, so the log entry is
// published exactly when the change commits (transactional outbox).
package audit

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/httpx"
)

// Topic carries AdminActionRecorded events; analytics keeps them forever.
const Topic = "commerce.audit.v1"

const maxNoteRunes = 500

// Event builds the activity-log event for a staff request. The actor is read
// from the headers principal.Protect rebuilt from the gateway's signed token.
func Event(r *http.Request, producer, action, targetType, targetID, note string, now time.Time) contracts.Event[contracts.AdminActionData] {
	note = strings.TrimSpace(note)
	if runes := []rune(note); len(runes) > maxNoteRunes {
		note = string(runes[:maxNoteRunes])
	}
	return contracts.NewEvent(r.Context(), contracts.AdminActionRecorded, producer, targetType, targetID,
		httpx.CorrelationID(r), "", contracts.AdminActionData{
			ActorID:    r.Header.Get("X-Customer-ID"),
			ActorRole:  r.Header.Get("X-Principal-Role"),
			ActorEmail: r.Header.Get("X-Customer-Email"),
			Action:     action,
			TargetType: targetType,
			TargetID:   targetID,
			Note:       note,
		}, now.UTC())
}

// Record writes the activity-log event to the caller's outbox in tx.
func Record(ctx context.Context, tx pgx.Tx, r *http.Request, producer, action, targetType, targetID, note string) error {
	event := Event(r, producer, action, targetType, targetID, note, time.Now())
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)`,
		event.ID, Topic, event.Key, payload, event.OccurredAt)
	return err
}
