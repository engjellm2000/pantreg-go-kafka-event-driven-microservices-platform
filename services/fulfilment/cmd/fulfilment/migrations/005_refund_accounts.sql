-- How the order was paid decides how a return is refunded: a cash-on-delivery
-- order is refunded by bank transfer to the IBAN the customer gives.
ALTER TABLE shipments ADD COLUMN IF NOT EXISTS payment_method TEXT;
-- Shipments created before this column existed were cash orders: cash on
-- delivery was the only live payment method until now.
UPDATE shipments SET payment_method='COD' WHERE payment_method IS NULL;
ALTER TABLE return_requests ADD COLUMN IF NOT EXISTS refund_iban TEXT;
ALTER TABLE return_requests ADD COLUMN IF NOT EXISTS refund_account_holder TEXT;
ALTER TABLE return_requests ADD COLUMN IF NOT EXISTS refund_iban_last4 TEXT;
CREATE INDEX IF NOT EXISTS return_requests_refund_account_idx ON return_requests (status) WHERE refund_iban IS NOT NULL;
CREATE INDEX IF NOT EXISTS return_requests_order_idx ON return_requests (order_id, created_at DESC);
CREATE INDEX IF NOT EXISTS shipments_status_created_idx ON shipments (status, created_at, id);
