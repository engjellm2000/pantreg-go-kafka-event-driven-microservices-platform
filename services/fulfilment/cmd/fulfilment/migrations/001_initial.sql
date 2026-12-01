CREATE TABLE IF NOT EXISTS shipments (
  id TEXT PRIMARY KEY,
  order_id TEXT NOT NULL,
  customer_id TEXT NOT NULL,
  status TEXT NOT NULL CHECK (status IN ('AWAITING_PAYMENT','READY','DISPATCHED','IN_TRANSIT','DELIVERED','CANCELLED')),
  courier TEXT NOT NULL DEFAULT 'COD',
  tracking_number TEXT,
  address TEXT NOT NULL DEFAULT '',
  city TEXT NOT NULL DEFAULT '',
  postal_code TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS shipments_order_idx ON shipments(order_id);
CREATE INDEX IF NOT EXISTS shipments_customer_updated_idx
  ON shipments(customer_id, updated_at DESC);
CREATE TABLE IF NOT EXISTS return_requests (
  id TEXT PRIMARY KEY,
  order_id TEXT NOT NULL REFERENCES shipments(order_id),
  customer_id TEXT NOT NULL,
  reason TEXT NOT NULL CHECK (reason IN ('DAMAGED','WRONG_ITEM','NOT_AS_DESCRIBED','CHANGED_MIND','OTHER')),
  details TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL CHECK (status IN ('REQUESTED','APPROVED','REJECTED')),
  decision_note TEXT NOT NULL DEFAULT '',
  decided_by TEXT,
  decided_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS return_requests_active_order_idx
  ON return_requests(order_id) WHERE status IN ('REQUESTED','APPROVED');
CREATE INDEX IF NOT EXISTS return_requests_customer_idx
  ON return_requests(customer_id, created_at DESC);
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
CREATE INDEX IF NOT EXISTS outbox_unpublished_idx ON outbox (occurred_at) WHERE published_at IS NULL;
CREATE INDEX IF NOT EXISTS outbox_aggregate_order_idx
  ON outbox (topic,event_key,occurred_at,id) WHERE published_at IS NULL;
