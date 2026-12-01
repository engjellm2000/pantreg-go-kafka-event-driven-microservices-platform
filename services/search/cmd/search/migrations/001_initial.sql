CREATE TABLE IF NOT EXISTS search_products (
  product_id TEXT PRIMARY KEY,
  sku TEXT NOT NULL DEFAULT '',
  name TEXT NOT NULL,
  brand_name TEXT NOT NULL DEFAULT '',
  category TEXT NOT NULL DEFAULT 'Zgjedhje e veçantë',
  price_minor BIGINT NOT NULL CHECK (price_minor >= 0),
  currency CHAR(3) NOT NULL,
  merchant_id TEXT NOT NULL,
  merchant_name TEXT NOT NULL,
  merchant_type TEXT NOT NULL,
  search_text TEXT NOT NULL,
  image_urls JSONB NOT NULL DEFAULT '[]'::jsonb,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE search_products ADD COLUMN IF NOT EXISTS category TEXT NOT NULL DEFAULT 'Zgjedhje e veçantë';
ALTER TABLE search_products ADD COLUMN IF NOT EXISTS image_urls JSONB NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE search_products ADD COLUMN IF NOT EXISTS brand_name TEXT NOT NULL DEFAULT '';
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE INDEX IF NOT EXISTS search_products_name_idx ON search_products USING GIN (to_tsvector('simple', search_text));
CREATE INDEX IF NOT EXISTS search_products_text_trgm_idx ON search_products USING GIN (search_text gin_trgm_ops);
CREATE INDEX IF NOT EXISTS search_products_name_trgm_idx ON search_products USING GIN (name gin_trgm_ops);
CREATE INDEX IF NOT EXISTS search_products_category_idx ON search_products (category);
CREATE INDEX IF NOT EXISTS search_products_brand_idx ON search_products (lower(brand_name)) WHERE brand_name <> '';
CREATE INDEX IF NOT EXISTS search_products_merchant_idx ON search_products (merchant_id);
CREATE INDEX IF NOT EXISTS search_products_merchant_type_idx ON search_products (merchant_type);
CREATE INDEX IF NOT EXISTS search_products_currency_price_idx ON search_products (currency, price_minor);
CREATE INDEX IF NOT EXISTS search_products_updated_product_idx ON search_products (updated_at DESC, product_id DESC);
CREATE INDEX IF NOT EXISTS search_products_name_product_idx ON search_products (lower(name), product_id);
CREATE INDEX IF NOT EXISTS search_products_updated_product_keyset_idx ON search_products (updated_at DESC, product_id ASC);
CREATE INDEX IF NOT EXISTS search_products_currency_price_asc_keyset_idx ON search_products (currency, price_minor ASC, product_id ASC);
CREATE INDEX IF NOT EXISTS search_products_currency_price_desc_keyset_idx ON search_products (currency, price_minor DESC, product_id ASC);
CREATE TABLE IF NOT EXISTS processed_events (
  event_id TEXT PRIMARY KEY,
  processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
