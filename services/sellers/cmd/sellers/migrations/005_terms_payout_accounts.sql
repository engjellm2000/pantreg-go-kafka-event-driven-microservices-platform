-- The seller terms version a shop accepted, and when. Shops approved before
-- the terms existed accept them once from the seller panel.
ALTER TABLE sellers ADD COLUMN IF NOT EXISTS terms_version TEXT;
ALTER TABLE sellers ADD COLUMN IF NOT EXISTS terms_accepted_at TIMESTAMPTZ;

-- The bank account a shop's payouts are sent to. Only the shop owner sets
-- it; finance staff read it to pay.
CREATE TABLE IF NOT EXISTS seller_payout_accounts (
  seller_id TEXT PRIMARY KEY REFERENCES sellers(id),
  iban TEXT NOT NULL,
  account_holder TEXT NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_by TEXT NOT NULL
);
