-- "Often bought together": for each product, how many paid orders also
-- contained another product (both directions are stored). Only pairs from at
-- least minBoughtTogetherOrders different orders are shown, so a
-- recommendation never reveals one shopper's basket. Pairs not bought
-- together for a year are pruned.
CREATE TABLE IF NOT EXISTS analytics_co_purchases (
  product_id TEXT NOT NULL,
  other_id TEXT NOT NULL,
  orders BIGINT NOT NULL CHECK (orders > 0),
  last_at TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (product_id, other_id)
);
CREATE INDEX IF NOT EXISTS analytics_co_purchases_last_idx ON analytics_co_purchases (last_at);
