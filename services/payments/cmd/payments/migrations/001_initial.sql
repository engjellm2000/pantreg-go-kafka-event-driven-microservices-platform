CREATE TABLE IF NOT EXISTS payments (
 id TEXT PRIMARY KEY, order_id TEXT NOT NULL UNIQUE, status TEXT NOT NULL CHECK(status IN ('PENDING','CAPTURED','FAILED','REFUNDED')),
 amount_minor BIGINT NOT NULL CHECK(amount_minor >= 0), currency CHAR(3) NOT NULL, provider_reference TEXT UNIQUE,
 customer_id TEXT, payment_method TEXT NOT NULL DEFAULT 'COD', provider_order_id TEXT UNIQUE,
 provider_session_id TEXT, provider_redirect_url TEXT, provider_state TEXT NOT NULL DEFAULT 'NOT_STARTED',
 provider_payload JSONB,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE payments ADD COLUMN IF NOT EXISTS customer_id TEXT;
ALTER TABLE payments ADD COLUMN IF NOT EXISTS payment_method TEXT NOT NULL DEFAULT 'COD';
ALTER TABLE payments ADD COLUMN IF NOT EXISTS provider_order_id TEXT;
ALTER TABLE payments ADD COLUMN IF NOT EXISTS provider_session_id TEXT;
ALTER TABLE payments ADD COLUMN IF NOT EXISTS provider_redirect_url TEXT;
ALTER TABLE payments ADD COLUMN IF NOT EXISTS provider_state TEXT NOT NULL DEFAULT 'NOT_STARTED';
ALTER TABLE payments ADD COLUMN IF NOT EXISTS provider_payload JSONB;
ALTER TABLE payments ADD COLUMN IF NOT EXISTS refund_amount_minor BIGINT NOT NULL DEFAULT 0;
ALTER TABLE payments ADD COLUMN IF NOT EXISTS refund_reference TEXT;
ALTER TABLE payments ADD COLUMN IF NOT EXISTS order_closed BOOLEAN NOT NULL DEFAULT FALSE;
CREATE UNIQUE INDEX IF NOT EXISTS payments_provider_order_id_idx ON payments(provider_order_id) WHERE provider_order_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS payments_reconciliation_idx ON payments(updated_at)
 WHERE provider_state IN ('UNCERTAIN','CREATING_ORDER','CREATING_SESSION','REFUNDING','REFUND_REQUIRED');
CREATE TABLE IF NOT EXISTS processed_events (event_id TEXT PRIMARY KEY, processed_at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE TABLE IF NOT EXISTS cancelled_orders (
 order_id TEXT PRIMARY KEY,
 event_id TEXT NOT NULL,
 cancelled_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS failed_orders (
 order_id TEXT PRIMARY KEY,
 event_id TEXT NOT NULL,
 failed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS refunds (
 id TEXT PRIMARY KEY,
 idempotency_key TEXT,
 order_id TEXT NOT NULL,
 payment_id TEXT NOT NULL,
 amount_minor BIGINT NOT NULL CHECK(amount_minor > 0),
 currency CHAR(3) NOT NULL,
 reason TEXT NOT NULL,
 provider_reference TEXT,
 status TEXT NOT NULL CHECK(status IN ('REQUESTED','PROCESSING','SUCCEEDED','FAILED','UNCERTAIN')),
 requested_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 completed_at TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS refunds_idempotency_idx ON refunds(idempotency_key) WHERE idempotency_key IS NOT NULL;
CREATE TABLE IF NOT EXISTS provider_notifications (
 provider TEXT NOT NULL,
 notification_key TEXT PRIMARY KEY,
 received_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS provider_notifications_received_idx ON provider_notifications(received_at);
CREATE TABLE IF NOT EXISTS outbox (id TEXT PRIMARY KEY, topic TEXT NOT NULL, event_key TEXT NOT NULL, payload JSONB NOT NULL, occurred_at TIMESTAMPTZ NOT NULL, published_at TIMESTAMPTZ);
CREATE INDEX IF NOT EXISTS outbox_unpublished_idx ON outbox (occurred_at) WHERE published_at IS NULL;
CREATE INDEX IF NOT EXISTS outbox_aggregate_order_idx
  ON outbox (topic,event_key,occurred_at,id) WHERE published_at IS NULL;
-- Cash on delivery: AUTHORIZED means accepted, money collected at delivery.
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='payments_status_check'
                 AND pg_get_constraintdef(oid) LIKE '%AUTHORIZED%') THEN
    ALTER TABLE payments DROP CONSTRAINT IF EXISTS payments_status_check;
    ALTER TABLE payments ADD CONSTRAINT payments_status_check
      CHECK (status IN ('PENDING','AUTHORIZED','CAPTURED','FAILED','REFUNDED'));
  END IF;
END $$;
