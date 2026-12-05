-- The back-in-stock email names the product: the storefront sends the name
-- it shows when the shopper asks for the alert.
ALTER TABLE stock_alerts ADD COLUMN IF NOT EXISTS product_name TEXT NOT NULL DEFAULT '';
