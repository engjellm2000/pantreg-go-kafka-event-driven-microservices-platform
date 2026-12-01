CREATE TABLE IF NOT EXISTS order_workflows (
  order_id TEXT PRIMARY KEY,
  customer_id TEXT NOT NULL,
  status TEXT NOT NULL CHECK (status IN ('PROCESSING', 'AWAITING_PAYMENT', 'READY_FOR_FULFILMENT', 'FAILED', 'CANCELLED', 'REFUND_REQUIRED')),
  failure_reason TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE order_workflows DROP CONSTRAINT IF EXISTS order_workflows_status_check;
ALTER TABLE order_workflows ADD CONSTRAINT order_workflows_status_check
  CHECK (status IN ('PROCESSING', 'AWAITING_PAYMENT', 'READY_FOR_FULFILMENT', 'FAILED', 'CANCELLED', 'REFUND_REQUIRED'));
CREATE TABLE IF NOT EXISTS processed_events (
  event_id TEXT PRIMARY KEY,
  processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS order_workflows_status_updated_idx
  ON order_workflows(status, updated_at DESC);
CREATE TABLE IF NOT EXISTS outbox (
  id TEXT PRIMARY KEY,
  topic TEXT NOT NULL,
  event_key TEXT NOT NULL,
  payload JSONB NOT NULL,
  occurred_at TIMESTAMPTZ NOT NULL,
  published_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS outbox_unpublished_idx ON outbox (occurred_at) WHERE published_at IS NULL;
CREATE INDEX IF NOT EXISTS outbox_aggregate_order_idx
  ON outbox (topic,event_key,occurred_at,id) WHERE published_at IS NULL;
