-- One shipment per seller per order. Existing rows become ShopClass shipments.
ALTER TABLE return_requests DROP CONSTRAINT IF EXISTS return_requests_order_id_fkey;
DROP INDEX IF EXISTS shipments_order_idx;
ALTER TABLE shipments ADD COLUMN IF NOT EXISTS seller_id TEXT NOT NULL DEFAULT 'shopclass';
ALTER TABLE shipments ADD COLUMN IF NOT EXISTS seller_name TEXT NOT NULL DEFAULT 'ShopClass';
ALTER TABLE shipments ADD COLUMN IF NOT EXISTS lines JSONB NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE shipments ADD COLUMN IF NOT EXISTS recipient_name TEXT NOT NULL DEFAULT '';
ALTER TABLE shipments ADD COLUMN IF NOT EXISTS recipient_phone TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX IF NOT EXISTS shipments_order_seller_idx ON shipments(order_id, seller_id);
CREATE INDEX IF NOT EXISTS shipments_order_lookup_idx ON shipments(order_id);
CREATE INDEX IF NOT EXISTS shipments_seller_created_idx ON shipments(seller_id, created_at DESC);

-- Orders whose every shipment has been delivered (OrderDelivered emitted once).
CREATE TABLE IF NOT EXISTS delivered_orders (
  order_id TEXT PRIMARY KEY,
  delivered_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO delivered_orders(order_id)
  SELECT order_id FROM shipments GROUP BY order_id
  HAVING bool_and(status IN ('DELIVERED','CANCELLED')) AND bool_or(status='DELIVERED')
  ON CONFLICT DO NOTHING;

-- Returns: approved goods are received back before the refund is issued.
ALTER TABLE return_requests DROP CONSTRAINT IF EXISTS return_requests_status_check;
ALTER TABLE return_requests ADD CONSTRAINT return_requests_status_check
  CHECK (status IN ('REQUESTED','APPROVED','REJECTED','RECEIVED'));
ALTER TABLE return_requests ADD COLUMN IF NOT EXISTS received_at TIMESTAMPTZ;
ALTER TABLE return_requests ADD COLUMN IF NOT EXISTS restocked BOOLEAN NOT NULL DEFAULT FALSE;
