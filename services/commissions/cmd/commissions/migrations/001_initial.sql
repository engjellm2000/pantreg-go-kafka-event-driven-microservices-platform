CREATE TABLE IF NOT EXISTS commission_entries (
  id TEXT PRIMARY KEY,
  order_id TEXT NOT NULL,
  seller_id TEXT NOT NULL,
  gross_minor BIGINT NOT NULL CHECK (gross_minor >= 0),
  commission_minor BIGINT NOT NULL CHECK (commission_minor >= 0),
  payable_minor BIGINT NOT NULL,
  currency CHAR(3) NOT NULL,
  rule_version TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (order_id, seller_id)
);
CREATE INDEX IF NOT EXISTS commission_entries_seller_idx ON commission_entries(seller_id, created_at DESC);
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
CREATE INDEX IF NOT EXISTS outbox_aggregate_order_idx
  ON outbox (topic,event_key,occurred_at,id) WHERE published_at IS NULL;
CREATE INDEX IF NOT EXISTS outbox_unpublished_idx
  ON outbox (occurred_at) WHERE published_at IS NULL;
-- Accrual lifecycle: lines are recorded at placement (AWAITING_PAYMENT) and only
-- become seller payable (ACCRUED) once the order is paid. Cancelled/failed
-- orders are VOID. Refunds reverse accrued payable proportionally.
ALTER TABLE commission_entries ADD COLUMN IF NOT EXISTS state TEXT NOT NULL DEFAULT 'ACCRUED';
ALTER TABLE commission_entries ADD COLUMN IF NOT EXISTS order_total_minor BIGINT NOT NULL DEFAULT 0;
ALTER TABLE commission_entries ADD COLUMN IF NOT EXISTS reversed_minor BIGINT NOT NULL DEFAULT 0;
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='commission_entries_state_check') THEN
    ALTER TABLE commission_entries ADD CONSTRAINT commission_entries_state_check
      CHECK (state IN ('AWAITING_PAYMENT','ACCRUED','VOID'));
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='commission_entries_reversal_bound') THEN
    ALTER TABLE commission_entries ADD CONSTRAINT commission_entries_reversal_bound
      CHECK (reversed_minor >= 0 AND reversed_minor <= GREATEST(payable_minor,0));
  END IF;
END $$;
CREATE INDEX IF NOT EXISTS commission_entries_order_idx ON commission_entries(order_id);
