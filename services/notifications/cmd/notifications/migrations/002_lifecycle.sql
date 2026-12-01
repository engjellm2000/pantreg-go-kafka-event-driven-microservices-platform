-- Contact projections for lifecycle emails.
CREATE TABLE IF NOT EXISTS order_contacts (
  order_id TEXT PRIMARY KEY,
  email TEXT NOT NULL,
  name TEXT NOT NULL DEFAULT '',
  total_minor BIGINT NOT NULL DEFAULT 0,
  currency CHAR(3) NOT NULL DEFAULT 'EUR',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS seller_contacts (
  seller_id TEXT PRIMARY KEY,
  store_name TEXT NOT NULL DEFAULT '',
  contact_email TEXT NOT NULL
);
