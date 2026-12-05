-- Search ignores case and accents ("kepuce" finds "Këpucë"). search_folded
-- is the lowercased, accent-free search text; the full-text vector and the
-- trigram index use it. The translate() pairs must equal foldFrom/foldTo in
-- search_text.go, which folds the shopper's query the same way. (A generated
-- column cannot read another, so the vector repeats the expression.)
ALTER TABLE search_products ADD COLUMN IF NOT EXISTS search_folded TEXT
  GENERATED ALWAYS AS (translate(lower(search_text), 'ëçéèêáàâäíìîïóòôöúùûüñ', 'eceeeaaaaiiiioooouuuun')) STORED;
DROP INDEX IF EXISTS search_products_vector_idx;
ALTER TABLE search_products DROP COLUMN IF EXISTS search_vector;
ALTER TABLE search_products ADD COLUMN search_vector tsvector
  GENERATED ALWAYS AS (to_tsvector('simple', translate(lower(search_text), 'ëçéèêáàâäíìîïóòôöúùûüñ', 'eceeeaaaaiiiioooouuuun'))) STORED;
CREATE INDEX IF NOT EXISTS search_products_vector_idx ON search_products USING GIN (search_vector);
DROP INDEX IF EXISTS search_products_text_trgm_idx;
CREATE INDEX IF NOT EXISTS search_products_folded_trgm_idx ON search_products USING GIN (search_folded gin_trgm_ops);
