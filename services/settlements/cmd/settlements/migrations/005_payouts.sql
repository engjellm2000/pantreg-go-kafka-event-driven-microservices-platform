-- Payouts are created by finance staff from the admin console. The
-- Idempotency-Key makes a double click or a retry create one payout; the
-- request hash tells a retry from a different request reusing the key.
ALTER TABLE payout_batches ADD COLUMN IF NOT EXISTS idempotency_key TEXT;
ALTER TABLE payout_batches ADD COLUMN IF NOT EXISTS request_hash TEXT;
ALTER TABLE payout_batches ADD COLUMN IF NOT EXISTS bank_reference TEXT;
ALTER TABLE payout_batches ADD COLUMN IF NOT EXISTS note TEXT;
ALTER TABLE payout_batches ADD COLUMN IF NOT EXISTS created_by TEXT;
ALTER TABLE payout_batches ADD COLUMN IF NOT EXISTS decided_by TEXT;
ALTER TABLE payout_batches ADD COLUMN IF NOT EXISTS paid_at TIMESTAMPTZ;
CREATE UNIQUE INDEX IF NOT EXISTS payout_batches_idempotency_key_idx ON payout_batches (idempotency_key);
CREATE INDEX IF NOT EXISTS payout_batches_seller_created_idx ON payout_batches (seller_id, created_at DESC);
CREATE INDEX IF NOT EXISTS payout_batches_status_created_idx ON payout_batches (status, created_at DESC);
