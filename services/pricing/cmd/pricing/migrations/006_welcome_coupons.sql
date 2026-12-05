-- First-order coupons: a coupon may belong to one customer (only they can
-- apply it), and each verified account gets one welcome coupon.
ALTER TABLE coupons ADD COLUMN IF NOT EXISTS owner_customer_id TEXT;
CREATE INDEX IF NOT EXISTS coupons_owner_idx ON coupons (owner_customer_id) WHERE owner_customer_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS welcome_coupons (
  customer_id TEXT PRIMARY KEY,
  code TEXT NOT NULL REFERENCES coupons(code),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
