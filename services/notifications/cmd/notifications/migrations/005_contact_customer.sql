-- Who placed the order, so guest emails can carry a tracking link (guests
-- have no account to sign in to). NULL for orders recorded before this.
ALTER TABLE order_contacts ADD COLUMN IF NOT EXISTS customer_id TEXT;
