-- "Email me offers": price drops on saved products, cart reminders and the
-- first-order coupon email are sent only with this consent. Off by default.
ALTER TABLE users ADD COLUMN IF NOT EXISTS offers_opt_in BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE users ADD COLUMN IF NOT EXISTS offers_updated_at TIMESTAMPTZ;
