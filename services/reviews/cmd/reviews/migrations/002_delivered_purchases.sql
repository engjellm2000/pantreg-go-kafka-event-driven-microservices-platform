-- A purchase becomes reviewable ("verified") when the order is delivered,
-- not when it is placed: a cancelled or undelivered order must not let its
-- customer review the product. OrderPlaced records what each order contained;
-- OrderDelivered (fulfilment topic) promotes those lines into
-- verified_purchases. Either event may arrive first.
CREATE TABLE IF NOT EXISTS order_purchases (
  order_id TEXT NOT NULL,
  product_id TEXT NOT NULL,
  customer_id TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (order_id, product_id)
);

CREATE TABLE IF NOT EXISTS delivered_orders (
  order_id TEXT PRIMARY KEY,
  customer_id TEXT NOT NULL,
  delivered_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
