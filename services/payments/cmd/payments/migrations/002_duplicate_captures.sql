-- Verified provider captures beyond the first for one order: the customer was
-- charged twice and the extra capture must be refunded.
CREATE TABLE IF NOT EXISTS duplicate_captures (
  provider_reference TEXT PRIMARY KEY,
  order_id TEXT NOT NULL,
  payment_id TEXT NOT NULL,
  amount_minor BIGINT NOT NULL,
  currency CHAR(3) NOT NULL,
  detected_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  resolved_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS duplicate_captures_open_idx ON duplicate_captures(detected_at) WHERE resolved_at IS NULL;
