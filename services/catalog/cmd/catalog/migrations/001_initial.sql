CREATE TABLE IF NOT EXISTS products (
  id TEXT PRIMARY KEY,
  sku TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  brand_name TEXT NOT NULL DEFAULT '',
  description TEXT NOT NULL DEFAULT '',
  details JSONB NOT NULL DEFAULT '{}'::jsonb,
  source_url TEXT NOT NULL DEFAULT '',
  price_minor BIGINT NOT NULL CHECK (price_minor >= 0),
  compare_at_price_minor BIGINT,
  currency CHAR(3) NOT NULL,
  merchant_id TEXT NOT NULL DEFAULT 'shopclass',
  merchant_name TEXT NOT NULL DEFAULT 'ShopClass',
  merchant_type TEXT NOT NULL DEFAULT 'OWN' CHECK (merchant_type IN ('OWN', 'PARTNER')),
  category TEXT NOT NULL DEFAULT 'Zgjedhje e veçantë',
  image_urls JSONB NOT NULL DEFAULT '[]'::jsonb,
  estimated_delivery_min_business_days INTEGER,
  estimated_delivery_max_business_days INTEGER,
  published BOOLEAN NOT NULL DEFAULT FALSE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS homepage_content (
  id SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  draft_config JSONB,
  published_config JSONB,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  published_at TIMESTAMPTZ
);
ALTER TABLE products ADD COLUMN IF NOT EXISTS merchant_id TEXT NOT NULL DEFAULT 'shopclass';
ALTER TABLE products ADD COLUMN IF NOT EXISTS merchant_name TEXT NOT NULL DEFAULT 'ShopClass';
ALTER TABLE products ADD COLUMN IF NOT EXISTS merchant_type TEXT NOT NULL DEFAULT 'OWN';
ALTER TABLE products ADD COLUMN IF NOT EXISTS brand_name TEXT NOT NULL DEFAULT '';
ALTER TABLE products ADD COLUMN IF NOT EXISTS description TEXT NOT NULL DEFAULT '';
ALTER TABLE products ADD COLUMN IF NOT EXISTS details JSONB NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE products ADD COLUMN IF NOT EXISTS source_url TEXT NOT NULL DEFAULT '';
ALTER TABLE products ADD COLUMN IF NOT EXISTS compare_at_price_minor BIGINT;
ALTER TABLE products ADD COLUMN IF NOT EXISTS category TEXT NOT NULL DEFAULT 'Zgjedhje e veçantë';
ALTER TABLE products ADD COLUMN IF NOT EXISTS image_urls JSONB NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE products ADD COLUMN IF NOT EXISTS estimated_delivery_min_business_days INTEGER;
ALTER TABLE products ADD COLUMN IF NOT EXISTS estimated_delivery_max_business_days INTEGER;
ALTER TABLE products ADD COLUMN IF NOT EXISTS seller_owner_id TEXT;
ALTER TABLE products ADD COLUMN IF NOT EXISTS listing_status TEXT NOT NULL DEFAULT 'PUBLISHED';
DO $$ BEGIN
  ALTER TABLE products ADD CONSTRAINT products_compare_at_price_check
    CHECK (compare_at_price_minor IS NULL OR compare_at_price_minor > price_minor);
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;
DO $$ BEGIN
  ALTER TABLE products ADD CONSTRAINT products_listing_status_check CHECK (listing_status IN ('DRAFT', 'PENDING_REVIEW', 'PUBLISHED', 'REJECTED', 'SUSPENDED'));
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;
DO $$ BEGIN
  ALTER TABLE products ADD CONSTRAINT products_delivery_window_check CHECK (
    (estimated_delivery_min_business_days IS NULL AND estimated_delivery_max_business_days IS NULL)
    OR (
      estimated_delivery_min_business_days IS NOT NULL
      AND estimated_delivery_max_business_days IS NOT NULL
      AND
      estimated_delivery_min_business_days BETWEEN 1 AND 60
      AND estimated_delivery_max_business_days BETWEEN estimated_delivery_min_business_days AND 60
    )
  );
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;
UPDATE products SET listing_status='PUBLISHED' WHERE published AND listing_status <> 'PUBLISHED';
CREATE INDEX IF NOT EXISTS products_seller_owner_idx ON products (seller_owner_id, created_at DESC);
CREATE INDEX IF NOT EXISTS products_seller_owner_page_idx ON products (seller_owner_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS products_listing_review_idx ON products (listing_status, created_at DESC);
CREATE INDEX IF NOT EXISTS products_public_created_idx
  ON products (created_at DESC, id DESC) WHERE published AND listing_status='PUBLISHED';
CREATE INDEX IF NOT EXISTS products_public_lower_category_currency_idx
  ON products (lower(category), currency, created_at DESC, id DESC)
  WHERE published AND listing_status='PUBLISHED';
CREATE INDEX IF NOT EXISTS products_public_merchant_currency_idx
  ON products (merchant_id, currency, created_at DESC, id DESC)
  WHERE published AND listing_status='PUBLISHED';
CREATE TABLE IF NOT EXISTS outbox (
  id TEXT PRIMARY KEY,
  topic TEXT NOT NULL,
  event_key TEXT NOT NULL,
  payload JSONB NOT NULL,
  occurred_at TIMESTAMPTZ NOT NULL,
  published_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS outbox_unpublished_idx ON outbox (occurred_at) WHERE published_at IS NULL;
CREATE INDEX IF NOT EXISTS outbox_aggregate_order_idx
  ON outbox (topic,event_key,occurred_at,id) WHERE published_at IS NULL;
CREATE TABLE IF NOT EXISTS processed_events (
  event_id TEXT PRIMARY KEY,
  processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
