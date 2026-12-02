-- When each shipment was delivered: the 14-day return window counts from the
-- order's last delivery. DELIVERED is final, so for shipments delivered
-- before this column existed updated_at is their delivery time.
ALTER TABLE shipments ADD COLUMN IF NOT EXISTS delivered_at TIMESTAMPTZ;
UPDATE shipments SET delivered_at = updated_at WHERE status = 'DELIVERED' AND delivered_at IS NULL;
