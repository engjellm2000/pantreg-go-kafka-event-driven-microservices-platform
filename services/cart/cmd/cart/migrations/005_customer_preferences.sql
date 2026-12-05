-- Each customer's latest "email me offers" consent, from identity. Price-drop
-- and cart-reminder emails go only to customers with offers_opt_in.
CREATE TABLE IF NOT EXISTS customer_preferences (
  customer_id TEXT PRIMARY KEY,
  offers_opt_in BOOLEAN NOT NULL,
  changed_at TIMESTAMPTZ NOT NULL
);
