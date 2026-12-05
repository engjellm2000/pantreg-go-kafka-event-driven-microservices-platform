-- The cart a signed-in shopper is building in the storefront (which keeps it
-- in the browser), copied here so one reminder can be emailed when it is left
-- for a while. An emptied cart (ordered or cleared) is deleted.
CREATE TABLE IF NOT EXISTS saved_carts (
  customer_id TEXT PRIMARY KEY,
  recipient_email TEXT NOT NULL,
  lines JSONB NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  reminded_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS saved_carts_due_idx ON saved_carts (updated_at) WHERE reminded_at IS NULL;
