ALTER TABLE seller_balances DROP CONSTRAINT IF EXISTS seller_balances_pkey;
ALTER TABLE seller_balances DROP CONSTRAINT IF EXISTS seller_balances_seller_currency_pkey;
ALTER TABLE seller_balances ADD CONSTRAINT seller_balances_seller_currency_pkey PRIMARY KEY (seller_id, currency);
