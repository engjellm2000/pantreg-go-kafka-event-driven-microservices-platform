CREATE TABLE IF NOT EXISTS stock (product_id TEXT PRIMARY KEY, available_quantity INTEGER NOT NULL CHECK (available_quantity >= 0), updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE TABLE IF NOT EXISTS stock_alerts (
    customer_id TEXT NOT NULL,
    product_id TEXT NOT NULL,
    recipient_email TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE','NOTIFIED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    notified_at TIMESTAMPTZ,
    PRIMARY KEY (customer_id, product_id),
    CHECK ((status = 'ACTIVE' AND notified_at IS NULL) OR (status = 'NOTIFIED' AND notified_at IS NOT NULL))
);
CREATE INDEX IF NOT EXISTS stock_alerts_active_idx
    ON stock_alerts (created_at) WHERE status = 'ACTIVE';
CREATE TABLE IF NOT EXISTS reservations (id TEXT PRIMARY KEY, order_id TEXT NOT NULL, product_id TEXT NOT NULL, quantity INTEGER NOT NULL CHECK (quantity > 0), status TEXT NOT NULL CHECK (status IN ('ACTIVE', 'CONFIRMED', 'RELEASED', 'EXPIRED')), expires_at TIMESTAMPTZ NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now());
ALTER TABLE reservations DROP CONSTRAINT IF EXISTS reservations_order_id_key;
CREATE UNIQUE INDEX IF NOT EXISTS reservations_order_product_idx ON reservations(order_id, product_id);
CREATE INDEX IF NOT EXISTS reservations_expiry_idx ON reservations (expires_at) WHERE status = 'ACTIVE';
CREATE TABLE IF NOT EXISTS processed_events (event_id TEXT PRIMARY KEY, processed_at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE TABLE IF NOT EXISTS outbox (id TEXT PRIMARY KEY, topic TEXT NOT NULL, event_key TEXT NOT NULL, payload JSONB NOT NULL, occurred_at TIMESTAMPTZ NOT NULL, published_at TIMESTAMPTZ);
CREATE INDEX IF NOT EXISTS outbox_unpublished_idx ON outbox (occurred_at) WHERE published_at IS NULL;
CREATE INDEX IF NOT EXISTS outbox_aggregate_order_idx
  ON outbox (topic,event_key,occurred_at,id) WHERE published_at IS NULL;
