-- Everything a product card shows comes from the index, so the storefront
-- needs no per-result catalog lookups: the struck-through compare-at price and
-- the delivery estimate join the image URLs already stored here.
ALTER TABLE search_products ADD COLUMN IF NOT EXISTS compare_at_price_minor BIGINT;
ALTER TABLE search_products ADD COLUMN IF NOT EXISTS estimated_delivery_min_business_days INTEGER;
ALTER TABLE search_products ADD COLUMN IF NOT EXISTS estimated_delivery_max_business_days INTEGER;
