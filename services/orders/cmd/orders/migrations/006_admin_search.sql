-- Staff search orders by the short number customers see (an ID prefix), by
-- email and by the last eight digits of the phone number.
CREATE INDEX IF NOT EXISTS orders_id_prefix_idx ON orders (id text_pattern_ops);
CREATE INDEX IF NOT EXISTS orders_contact_email_idx ON orders (lower(contact_email));
CREATE INDEX IF NOT EXISTS orders_contact_phone_idx ON orders (right(regexp_replace(contact_phone, '\D', '', 'g'), 8));
