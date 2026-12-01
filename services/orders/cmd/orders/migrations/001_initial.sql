CREATE TABLE IF NOT EXISTS orders (id TEXT PRIMARY KEY, customer_id TEXT NOT NULL, status TEXT NOT NULL CHECK (status IN ('PENDING_INVENTORY', 'PENDING_PAYMENT', 'PAID', 'FAILED', 'CANCELLED')), total_minor BIGINT NOT NULL CHECK (total_minor >= 0), currency CHAR(3) NOT NULL, idempotency_key TEXT NOT NULL UNIQUE, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE TABLE IF NOT EXISTS order_lines (order_id TEXT NOT NULL REFERENCES orders(id), product_id TEXT NOT NULL, quantity INTEGER NOT NULL CHECK (quantity > 0), unit_price_minor BIGINT NOT NULL CHECK (unit_price_minor >= 0), PRIMARY KEY (order_id, product_id));
ALTER TABLE order_lines ADD COLUMN IF NOT EXISTS merchant_id TEXT;
ALTER TABLE order_lines ADD COLUMN IF NOT EXISTS merchant_name TEXT;
ALTER TABLE order_lines ADD COLUMN IF NOT EXISTS merchant_type TEXT;
CREATE TABLE IF NOT EXISTS processed_events (event_id TEXT PRIMARY KEY, processed_at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE TABLE IF NOT EXISTS outbox (id TEXT PRIMARY KEY, topic TEXT NOT NULL, event_key TEXT NOT NULL, payload JSONB NOT NULL, occurred_at TIMESTAMPTZ NOT NULL, published_at TIMESTAMPTZ);
CREATE INDEX IF NOT EXISTS outbox_unpublished_idx ON outbox (occurred_at) WHERE published_at IS NULL;
CREATE INDEX IF NOT EXISTS outbox_aggregate_order_idx
  ON outbox (topic,event_key,occurred_at,id) WHERE published_at IS NULL;
ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_idempotency_key_key;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS contact_name TEXT;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS contact_email TEXT;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS contact_phone TEXT;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS delivery_address TEXT;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS delivery_city TEXT;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS delivery_postal_code TEXT;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS delivery_note TEXT;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS checkout_id TEXT;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS payment_method TEXT NOT NULL DEFAULT 'COD';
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
ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_status_check;
ALTER TABLE orders ADD CONSTRAINT orders_status_check CHECK (status IN
 ('PENDING_INVENTORY','PENDING_FRAUD_REVIEW','PENDING_PAYMENT','PENDING_FINANCE_APPROVAL','CONFIRMED','PAID','FAILED','CANCELLED','REFUND_REQUESTED','REFUNDED'));
ALTER TABLE orders ADD COLUMN IF NOT EXISTS reservation_confirmed BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS captured_payment_id TEXT;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS captured_provider_reference TEXT;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS fraud_decision TEXT NOT NULL DEFAULT 'ALLOW'
  CHECK (fraud_decision IN ('PENDING','ALLOW','REVIEW','DENY'));
ALTER TABLE orders ADD COLUMN IF NOT EXISTS inventory_reserved BOOLEAN NOT NULL DEFAULT FALSE;
CREATE INDEX IF NOT EXISTS orders_customer_created_idx
  ON orders (customer_id, created_at DESC);
CREATE INDEX IF NOT EXISTS orders_status_updated_idx
  ON orders (status, updated_at DESC);
-- Cash on delivery: payment accepted now, collected at delivery.
ALTER TABLE orders ADD COLUMN IF NOT EXISTS payment_authorized BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS authorized_payment_id TEXT;
