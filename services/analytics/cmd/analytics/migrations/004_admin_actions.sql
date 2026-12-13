-- The staff activity log: one row per AdminActionRecorded event. Kept
-- forever; the purge job never touches this table.
CREATE TABLE IF NOT EXISTS admin_actions (
  event_id TEXT PRIMARY KEY,
  occurred_at TIMESTAMPTZ NOT NULL,
  actor_id TEXT NOT NULL,
  actor_role TEXT NOT NULL,
  actor_email TEXT NOT NULL DEFAULT '',
  action TEXT NOT NULL,
  target_type TEXT NOT NULL,
  target_id TEXT NOT NULL,
  note TEXT NOT NULL DEFAULT '',
  received_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS admin_actions_time_idx ON admin_actions (occurred_at DESC, event_id DESC);
CREATE INDEX IF NOT EXISTS admin_actions_actor_idx ON admin_actions (actor_id, occurred_at DESC);
CREATE INDEX IF NOT EXISTS admin_actions_email_idx ON admin_actions (lower(actor_email), occurred_at DESC);
CREATE INDEX IF NOT EXISTS admin_actions_target_idx ON admin_actions (target_type, target_id, occurred_at DESC);
CREATE INDEX IF NOT EXISTS admin_actions_action_idx ON admin_actions (action, occurred_at DESC);
