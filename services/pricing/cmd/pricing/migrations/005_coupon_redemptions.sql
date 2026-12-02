-- One row per coupon redemption (a consumed quote), so that:
--  * a use is returned when its order fails or is cancelled before shipping
--    (released_at), exactly once;
--  * a per-customer limit can count a customer's uses that still stand.
-- Redemptions made before this migration have no row: they stay counted in
-- coupons.redemptions and are never returned.
ALTER TABLE coupons ADD COLUMN IF NOT EXISTS max_per_customer BIGINT
  CHECK (max_per_customer IS NULL OR max_per_customer > 0);

CREATE TABLE IF NOT EXISTS coupon_redemptions (
  quote_id TEXT PRIMARY KEY,
  code TEXT NOT NULL REFERENCES coupons(code),
  customer_id TEXT NOT NULL,
  order_id TEXT,
  redeemed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  released_at TIMESTAMPTZ,
  release_reason TEXT
);
CREATE INDEX IF NOT EXISTS coupon_redemptions_standing_idx
  ON coupon_redemptions (code, customer_id) WHERE released_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS coupon_redemptions_order_idx
  ON coupon_redemptions (order_id) WHERE order_id IS NOT NULL;
