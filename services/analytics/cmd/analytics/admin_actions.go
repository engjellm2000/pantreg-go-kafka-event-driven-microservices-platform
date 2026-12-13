package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/audit"
	"github.com/shopclass/commerce/platform/eventbus"
	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/staff"
)

const auditPageSize = 50

type auditEntry struct {
	ID         string    `json:"id"`
	OccurredAt time.Time `json:"occurredAt"`
	ActorID    string    `json:"actorId"`
	ActorRole  string    `json:"actorRole"`
	ActorEmail string    `json:"actorEmail,omitempty"`
	Action     string    `json:"action"`
	TargetType string    `json:"targetType"`
	TargetID   string    `json:"targetId"`
	Note       string    `json:"note,omitempty"`
}

type auditPageResponse struct {
	Items      []auditEntry `json:"items"`
	NextCursor string       `json:"nextCursor"`
}

type auditCursor struct {
	OccurredAt time.Time `json:"t"`
	ID         string    `json:"id"`
}

// consumeAdminActions projects the staff activity log.
func consumeAdminActions(ctx context.Context, a *app, brokers []string) {
	err := eventbus.Consume(ctx, brokers, audit.Topic, "analytics-admin-actions-v1", a.recordAdminAction)
	if err != nil {
		slog.Error("activity log consumer stopped", "error", err)
	}
}

// recordAdminAction stores one AdminActionRecorded event; replays are ignored.
func (a *app) recordAdminAction(ctx context.Context, raw []byte) error {
	var event contracts.Event[contracts.AdminActionData]
	if err := json.Unmarshal(raw, &event); err != nil {
		return err
	}
	if event.Type != contracts.AdminActionRecorded || event.ID == "" || event.Data.Action == "" {
		return nil
	}
	d := event.Data
	_, err := a.db.Exec(ctx, `INSERT INTO admin_actions(event_id,occurred_at,actor_id,actor_role,actor_email,action,target_type,target_id,note)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT (event_id) DO NOTHING`,
		event.ID, event.OccurredAt, d.ActorID, d.ActorRole, d.ActorEmail, d.Action, d.TargetType, d.TargetID, d.Note)
	return err
}

// adminAudit lists the activity log, newest first, filtered by actor (ID or
// email), action and target.
func (a *app) adminAudit(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.AuditRead) {
		return
	}
	query := r.URL.Query()
	var cursor *auditCursor
	if raw := query.Get("cursor"); raw != "" {
		decoded, err := base64.RawURLEncoding.DecodeString(raw)
		cursor = &auditCursor{}
		if err != nil || json.Unmarshal(decoded, cursor) != nil || cursor.ID == "" {
			httpx.Error(w, http.StatusBadRequest, "invalid pagination cursor")
			return
		}
	}
	var after *time.Time
	afterID := ""
	if cursor != nil {
		after, afterID = &cursor.OccurredAt, cursor.ID
	}
	rows, err := a.db.Query(r.Context(), `SELECT event_id,occurred_at,actor_id,actor_role,actor_email,action,target_type,target_id,note
		FROM admin_actions
		WHERE ($1='' OR actor_id=$1 OR lower(actor_email)=lower($1))
		  AND ($2='' OR action=$2)
		  AND ($3='' OR target_type=$3)
		  AND ($4='' OR target_id=$4)
		  AND ($5::timestamptz IS NULL OR (occurred_at,event_id) < ($5,$6))
		ORDER BY occurred_at DESC, event_id DESC LIMIT $7`,
		strings.TrimSpace(query.Get("actor")), strings.TrimSpace(query.Get("action")),
		strings.TrimSpace(query.Get("targetType")), strings.TrimSpace(query.Get("targetId")),
		after, afterID, auditPageSize+1)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read the activity log")
		return
	}
	defer rows.Close()
	page := auditPageResponse{Items: []auditEntry{}}
	for rows.Next() {
		var entry auditEntry
		if err := rows.Scan(&entry.ID, &entry.OccurredAt, &entry.ActorID, &entry.ActorRole, &entry.ActorEmail,
			&entry.Action, &entry.TargetType, &entry.TargetID, &entry.Note); err != nil {
			httpx.Error(w, http.StatusServiceUnavailable, "could not read the activity log")
			return
		}
		page.Items = append(page.Items, entry)
	}
	if rows.Err() != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not read the activity log")
		return
	}
	if len(page.Items) > auditPageSize {
		page.Items = page.Items[:auditPageSize]
		last := page.Items[auditPageSize-1]
		encoded, _ := json.Marshal(auditCursor{OccurredAt: last.OccurredAt, ID: last.ID})
		page.NextCursor = base64.RawURLEncoding.EncodeToString(encoded)
	}
	httpx.JSON(w, http.StatusOK, page)
}
