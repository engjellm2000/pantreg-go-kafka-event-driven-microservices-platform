-- Store the full-text vector once per write instead of recomputing
-- to_tsvector() for every row on every query.
ALTER TABLE search_products ADD COLUMN IF NOT EXISTS search_vector tsvector
  GENERATED ALWAYS AS (to_tsvector('simple', search_text)) STORED;
CREATE INDEX IF NOT EXISTS search_products_vector_idx ON search_products USING GIN (search_vector);
DROP INDEX IF EXISTS search_products_name_idx;
