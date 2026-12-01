-- Product name snapshot for quote, order and invoice lines.
ALTER TABLE prices ADD COLUMN IF NOT EXISTS product_name TEXT NOT NULL DEFAULT '';
