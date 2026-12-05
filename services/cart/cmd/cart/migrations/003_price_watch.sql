-- Price-drop emails for saved products. Each saved product remembers who to
-- tell (the verified email at the time it was saved) and the price it is
-- compared against; product_prices keeps the latest published price and name.
ALTER TABLE wishlist_items ADD COLUMN IF NOT EXISTS recipient_email TEXT NOT NULL DEFAULT '';
ALTER TABLE wishlist_items ADD COLUMN IF NOT EXISTS reference_price_minor BIGINT;
ALTER TABLE wishlist_items ADD COLUMN IF NOT EXISTS reference_currency TEXT;
CREATE INDEX IF NOT EXISTS wishlist_items_product_idx ON wishlist_items (product_id);

CREATE TABLE IF NOT EXISTS product_prices (
  product_id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  price_minor BIGINT NOT NULL,
  currency TEXT NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
