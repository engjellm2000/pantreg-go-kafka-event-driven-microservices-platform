CREATE TABLE IF NOT EXISTS fraud_assessments (
  order_id TEXT PRIMARY KEY,
  customer_id TEXT NOT NULL,
  total_minor BIGINT NOT NULL CHECK (total_minor >= 0),
  currency CHAR(3) NOT NULL,
  item_count INTEGER NOT NULL CHECK (item_count > 0),
  score INTEGER NOT NULL CHECK (score BETWEEN 0 AND 100),
  decision TEXT NOT NULL CHECK (decision IN ('ALLOW', 'REVIEW', 'DENY', 'CLOSED')),
  reason_codes JSONB NOT NULL DEFAULT '[]'::jsonb,
  policy_version TEXT NOT NULL,
  reviewed_by TEXT,
  review_note TEXT,
  created_at TIMESTAMPTZ NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE fraud_assessments DROP CONSTRAINT IF EXISTS fraud_assessments_decision_check;
ALTER TABLE fraud_assessments ADD CONSTRAINT fraud_assessments_decision_check
  CHECK (decision IN ('ALLOW', 'REVIEW', 'DENY', 'CLOSED'));
CREATE INDEX IF NOT EXISTS fraud_assessments_customer_created_idx
  ON fraud_assessments (customer_id, created_at DESC);
CREATE INDEX IF NOT EXISTS fraud_assessments_review_queue_idx
  ON fraud_assessments (created_at, order_id) WHERE decision = 'REVIEW';
CREATE TABLE IF NOT EXISTS processed_events (
  event_id TEXT PRIMARY KEY,
  processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS outbox (
  id TEXT PRIMARY KEY,
  topic TEXT NOT NULL,
  event_key TEXT NOT NULL,
  payload JSONB NOT NULL,
  occurred_at TIMESTAMPTZ NOT NULL,
  published_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS outbox_unpublished_idx
  ON outbox (occurred_at) WHERE published_at IS NULL;
CREATE INDEX IF NOT EXISTS outbox_aggregate_order_idx
  ON outbox (topic,event_key,occurred_at,id) WHERE published_at IS NULL;
