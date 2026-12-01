-- VAT rate carried by each (VAT-inclusive) price; totals breakdown on quotes;
-- platform-funded coupons.
ALTER TABLE prices ADD COLUMN IF NOT EXISTS vat_rate_bps BIGINT NOT NULL DEFAULT 1800;
ALTER TABLE quotes ADD COLUMN IF NOT EXISTS coupon_code TEXT;
ALTER TABLE quotes ADD COLUMN IF NOT EXISTS breakdown JSONB;
CREATE TABLE IF NOT EXISTS coupons (
  code TEXT PRIMARY KEY,
  percent_bps BIGINT NOT NULL DEFAULT 0 CHECK (percent_bps BETWEEN 0 AND 10000),
  amount_minor BIGINT NOT NULL DEFAULT 0 CHECK (amount_minor >= 0),
  currency CHAR(3),
  min_subtotal_minor BIGINT NOT NULL DEFAULT 0 CHECK (min_subtotal_minor >= 0),
  starts_at TIMESTAMPTZ,
  ends_at TIMESTAMPTZ,
  max_redemptions BIGINT CHECK (max_redemptions IS NULL OR max_redemptions > 0),
  redemptions BIGINT NOT NULL DEFAULT 0,
  active BOOLEAN NOT NULL DEFAULT TRUE,
  created_by TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  CHECK ((percent_bps > 0) <> (amount_minor > 0)),
  CHECK (max_redemptions IS NULL OR redemptions <= max_redemptions)
);
