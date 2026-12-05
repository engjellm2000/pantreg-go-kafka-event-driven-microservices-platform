-- Sellers' statistics per listing (GET /v1/seller/analytics).

-- Which shop sells each product, learned from ProductPublished and order
-- lines, so a seller's statistics cover only their own listings.
CREATE TABLE IF NOT EXISTS analytics_products (
  product_id TEXT PRIMARY KEY,
  merchant_id TEXT NOT NULL,
  name TEXT NOT NULL DEFAULT '',
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS analytics_products_merchant_idx ON analytics_products (merchant_id);

-- Product page views and add-to-cart clicks per product and UTC day. The
-- storefront reports each at most once per browser session; nothing about the
-- shopper is stored. Kept 30 days, like the sales aggregates.
CREATE TABLE IF NOT EXISTS analytics_product_activity_daily (
  day DATE NOT NULL,
  product_id TEXT NOT NULL,
  views BIGINT NOT NULL DEFAULT 0,
  cart_adds BIGINT NOT NULL DEFAULT 0,
  PRIMARY KEY (day, product_id)
);

-- Gross sales of paid orders (VAT included, after discounts), next to the
-- paid order and unit counts. Counted from this release on.
ALTER TABLE analytics_purchase_lines ADD COLUMN IF NOT EXISTS revenue_minor BIGINT NOT NULL DEFAULT 0;
ALTER TABLE analytics_product_interest_daily ADD COLUMN IF NOT EXISTS revenue_minor BIGINT NOT NULL DEFAULT 0;
