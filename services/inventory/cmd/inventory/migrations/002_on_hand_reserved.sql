-- Stock model: on_hand = physical units not yet dispatched; reserved = units
-- held for unpaid orders plus units sold but not yet dispatched; available is
-- derived. Releasing a hold only lowers reserved, so it can never create stock
-- that does not exist (the previous absolute "available" overwrite could).
ALTER TABLE stock ADD COLUMN IF NOT EXISTS on_hand INTEGER;
ALTER TABLE stock ADD COLUMN IF NOT EXISTS reserved INTEGER NOT NULL DEFAULT 0;
-- Confirmed reservations from the old model were already deducted and have no
-- dispatch tracking; treat them as fulfilled.
ALTER TABLE reservations DROP CONSTRAINT IF EXISTS reservations_status_check;
ALTER TABLE reservations ADD CONSTRAINT reservations_status_check
  CHECK (status IN ('ACTIVE','CONFIRMED','FULFILLED','RELEASED','EXPIRED'));
UPDATE reservations SET status='FULFILLED' WHERE status='CONFIRMED';
UPDATE stock s SET reserved = COALESCE((SELECT sum(quantity) FROM reservations r
  WHERE r.product_id=s.product_id AND r.status='ACTIVE'), 0);
UPDATE stock SET on_hand = available_quantity + reserved;
ALTER TABLE stock ALTER COLUMN on_hand SET NOT NULL;
ALTER TABLE stock DROP COLUMN available_quantity;
ALTER TABLE stock ADD COLUMN available_quantity INTEGER GENERATED ALWAYS AS (on_hand - reserved) STORED;
ALTER TABLE stock ADD CONSTRAINT stock_quantities_check CHECK (on_hand >= 0 AND reserved >= 0 AND reserved <= on_hand);
