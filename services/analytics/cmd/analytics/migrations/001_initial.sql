CREATE TABLE IF NOT EXISTS analytics_events (
  event_id TEXT PRIMARY KEY,
  event_type TEXT NOT NULL,
  topic TEXT NOT NULL,
  aggregate_key TEXT NOT NULL,
  correlation_id TEXT NOT NULL,
  occurred_at TIMESTAMPTZ NOT NULL,
  received_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS analytics_events_type_idx ON analytics_events (event_type, occurred_at);

CREATE TABLE IF NOT EXISTS analytics_purchase_lines (
  order_id TEXT NOT NULL,
  product_id TEXT NOT NULL,
  merchant_id TEXT NOT NULL,
  quantity BIGINT NOT NULL CHECK (quantity > 0),
  recorded_at TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (order_id, product_id)
);
CREATE INDEX IF NOT EXISTS analytics_purchase_lines_recorded_idx
  ON analytics_purchase_lines (recorded_at);

CREATE TABLE IF NOT EXISTS analytics_paid_orders (
  order_id TEXT PRIMARY KEY,
  paid_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS analytics_paid_orders_paid_at_idx
  ON analytics_paid_orders (paid_at);

CREATE TABLE IF NOT EXISTS analytics_product_interest_daily (
  day DATE NOT NULL,
  product_id TEXT NOT NULL,
  merchant_id TEXT NOT NULL,
  paid_orders BIGINT NOT NULL CHECK (paid_orders > 0),
  units BIGINT NOT NULL CHECK (units > 0),
  PRIMARY KEY (day, product_id, merchant_id)
);
CREATE INDEX IF NOT EXISTS analytics_product_interest_merchant_day_idx
  ON analytics_product_interest_daily (merchant_id, day, product_id);
