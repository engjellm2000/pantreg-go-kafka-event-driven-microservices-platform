-- A seller's description of each product photo, in the order of image_urls,
-- used as the photo's alt text on the product page ('' = not described).
ALTER TABLE products ADD COLUMN IF NOT EXISTS image_alts JSONB NOT NULL DEFAULT '[]'::jsonb;
