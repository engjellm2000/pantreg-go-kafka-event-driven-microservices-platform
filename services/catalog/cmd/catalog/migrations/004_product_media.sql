-- Product photos sellers upload. The files live in S3-compatible storage
-- (S3_BUCKET); this table records which seller owns each one, for listing
-- checks and the per-seller limit.
CREATE TABLE IF NOT EXISTS product_media (
  object_key TEXT PRIMARY KEY,
  seller_id TEXT NOT NULL,
  bytes INTEGER NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS product_media_seller_idx ON product_media (seller_id, created_at);
