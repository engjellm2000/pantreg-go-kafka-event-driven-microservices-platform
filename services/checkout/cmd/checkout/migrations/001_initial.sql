CREATE TABLE IF NOT EXISTS checkouts (
  id TEXT PRIMARY KEY,
  customer_id TEXT NOT NULL,
  product_id TEXT NOT NULL,
  quantity INTEGER NOT NULL CHECK (quantity > 0),
  total_minor BIGINT NOT NULL CHECK (total_minor >= 0),
  currency CHAR(3) NOT NULL,
  status TEXT NOT NULL CHECK (status IN ('STARTED', 'COMPLETED', 'FAILED')),
  idempotency_key TEXT NOT NULL UNIQUE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE checkouts ADD COLUMN IF NOT EXISTS quote_id TEXT;
ALTER TABLE checkouts ADD COLUMN IF NOT EXISTS contact_name TEXT;
ALTER TABLE checkouts ADD COLUMN IF NOT EXISTS contact_email TEXT;
ALTER TABLE checkouts ADD COLUMN IF NOT EXISTS contact_phone TEXT;
ALTER TABLE checkouts ADD COLUMN IF NOT EXISTS delivery_address TEXT;
ALTER TABLE checkouts ADD COLUMN IF NOT EXISTS delivery_city TEXT;
ALTER TABLE checkouts ADD COLUMN IF NOT EXISTS delivery_postal_code TEXT;
ALTER TABLE checkouts ADD COLUMN IF NOT EXISTS delivery_note TEXT;
ALTER TABLE checkouts DROP CONSTRAINT IF EXISTS checkouts_idempotency_key_key;
CREATE TABLE IF NOT EXISTS idempotency_records (
  principal_id TEXT NOT NULL,
  endpoint TEXT NOT NULL,
  idempotency_key TEXT NOT NULL,
  request_hash TEXT NOT NULL,
  response_status INTEGER NOT NULL DEFAULT 0,
  response_body BYTEA,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (principal_id, endpoint, idempotency_key)
);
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
