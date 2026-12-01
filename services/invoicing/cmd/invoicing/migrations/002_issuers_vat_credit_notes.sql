-- Invoices are issued per seller of record (one per order and issuer), carry
-- VAT per line, and are corrected by credit notes. Numbers are gap-free per
-- issuer, series and year.
ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_order_id_key;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS document_type TEXT NOT NULL DEFAULT 'INVOICE'
  CHECK (document_type IN ('INVOICE','CREDIT_NOTE'));
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS issuer_id TEXT NOT NULL DEFAULT 'shopclass';
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS issuer_name TEXT NOT NULL DEFAULT 'ShopClass';
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS issuer_legal_name TEXT NOT NULL DEFAULT '';
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS issuer_tax_number TEXT NOT NULL DEFAULT '';
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS issuer_address TEXT NOT NULL DEFAULT '';
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS buyer_name TEXT NOT NULL DEFAULT '';
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS buyer_address TEXT NOT NULL DEFAULT '';
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS vat_minor BIGINT NOT NULL DEFAULT 0;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS related_invoice_id TEXT REFERENCES invoices(id);
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS source_reference TEXT;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS fiscal_status TEXT NOT NULL DEFAULT 'NOT_FISCALIZED';
CREATE UNIQUE INDEX IF NOT EXISTS invoices_order_issuer_idx ON invoices(order_id, issuer_id) WHERE document_type='INVOICE';
CREATE UNIQUE INDEX IF NOT EXISTS invoices_credit_source_idx ON invoices(related_invoice_id, source_reference) WHERE document_type='CREDIT_NOTE';
CREATE INDEX IF NOT EXISTS invoices_order_idx ON invoices(order_id);

ALTER TABLE invoice_lines ADD COLUMN IF NOT EXISTS description TEXT NOT NULL DEFAULT '';
ALTER TABLE invoice_lines ADD COLUMN IF NOT EXISTS vat_rate_bps BIGINT NOT NULL DEFAULT 1800;
ALTER TABLE invoice_lines ADD COLUMN IF NOT EXISTS vat_minor BIGINT NOT NULL DEFAULT 0;
ALTER TABLE invoice_lines ADD COLUMN IF NOT EXISTS discount_minor BIGINT NOT NULL DEFAULT 0;
ALTER TABLE invoice_lines ADD COLUMN IF NOT EXISTS line_total_minor BIGINT NOT NULL DEFAULT 0;
UPDATE invoice_lines SET line_total_minor = unit_price_minor * quantity WHERE line_total_minor = 0;

CREATE TABLE IF NOT EXISTS invoice_sequences (
  issuer_id TEXT NOT NULL,
  series TEXT NOT NULL,
  year INTEGER NOT NULL,
  last_number BIGINT NOT NULL,
  PRIMARY KEY (issuer_id, series, year)
);

-- Seller-of-record details, projected from marketplace.sellers.v1.
CREATE TABLE IF NOT EXISTS seller_profiles (
  seller_id TEXT PRIMARY KEY,
  store_name TEXT NOT NULL DEFAULT '',
  legal_name TEXT NOT NULL DEFAULT '',
  tax_number TEXT NOT NULL DEFAULT '',
  business_address TEXT NOT NULL DEFAULT '',
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
