-- Photos buyers add to a review. A photo is uploaded first (review_id NULL)
-- and attached when the review is submitted; it is shown only once the
-- review is approved. Unattached uploads are deleted after a day.
CREATE TABLE IF NOT EXISTS review_media (
  object_key TEXT PRIMARY KEY,
  customer_id TEXT NOT NULL,
  product_id TEXT NOT NULL,
  review_id TEXT REFERENCES reviews(id) ON DELETE CASCADE,
  position SMALLINT,
  bytes INTEGER NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS review_media_review_idx ON review_media (review_id, position);
CREATE INDEX IF NOT EXISTS review_media_customer_idx ON review_media (customer_id, created_at);
