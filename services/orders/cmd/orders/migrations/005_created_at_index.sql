-- orders_created_last_hour (the failure-ratio alert's denominator) filters on
-- created_at alone; without this index it walked the whole customer index.
CREATE INDEX IF NOT EXISTS orders_created_idx ON orders (created_at);
