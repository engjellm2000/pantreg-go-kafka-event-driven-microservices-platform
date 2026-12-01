-- Seller-of-record details: printed on the seller's invoices and used for
-- order notifications to the seller.
ALTER TABLE sellers ADD COLUMN IF NOT EXISTS tax_number TEXT NOT NULL DEFAULT '';
ALTER TABLE sellers ADD COLUMN IF NOT EXISTS business_address TEXT NOT NULL DEFAULT '';
ALTER TABLE sellers ADD COLUMN IF NOT EXISTS contact_email TEXT NOT NULL DEFAULT '';
