-- One order per checkout, enforced by the database (the original unique
-- idempotency constraint was dropped). Also indexes the consumer's lookup.
CREATE UNIQUE INDEX IF NOT EXISTS orders_checkout_id_unique ON orders(checkout_id) WHERE checkout_id IS NOT NULL;
