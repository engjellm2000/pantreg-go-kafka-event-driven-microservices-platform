CREATE TABLE IF NOT EXISTS prices (
  product_id TEXT NOT NULL,
  currency CHAR(3) NOT NULL,
  price_minor BIGINT NOT NULL CHECK (price_minor >= 0),
  merchant_id TEXT NOT NULL DEFAULT 'shopclass',
  merchant_name TEXT NOT NULL DEFAULT 'ShopClass',
  merchant_type TEXT NOT NULL DEFAULT 'OWN',
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (product_id, currency)
);
ALTER TABLE prices ADD COLUMN IF NOT EXISTS merchant_id TEXT NOT NULL DEFAULT 'shopclass';
ALTER TABLE prices ADD COLUMN IF NOT EXISTS merchant_name TEXT NOT NULL DEFAULT 'ShopClass';
ALTER TABLE prices ADD COLUMN IF NOT EXISTS merchant_type TEXT NOT NULL DEFAULT 'OWN';
CREATE TABLE IF NOT EXISTS processed_events (
  event_id TEXT PRIMARY KEY,
  processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS quotes (
  id TEXT PRIMARY KEY,
  cart_id TEXT NOT NULL,
  customer_id TEXT NOT NULL,
  currency CHAR(3) NOT NULL,
  total_minor BIGINT NOT NULL CHECK (total_minor >= 0),
  status TEXT NOT NULL CHECK (status IN ('ACTIVE', 'USED', 'EXPIRED')),
  lines JSONB NOT NULL,
  expires_at TIMESTAMPTZ NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS outbox (
  id TEXT PRIMARY KEY,
  topic TEXT NOT NULL,
  event_key TEXT NOT NULL,
  payload JSONB NOT NULL,
  occurred_at TIMESTAMPTZ NOT NULL,
  published_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS outbox_aggregate_order_idx
  ON outbox (topic,event_key,occurred_at,id) WHERE published_at IS NULL;
CREATE INDEX IF NOT EXISTS outbox_unpublished_idx
  ON outbox (occurred_at) WHERE published_at IS NULL;
