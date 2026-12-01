-- Seller earnings are held as pending until the refund window closes.
CREATE TABLE IF NOT EXISTS pending_releases (
  entry_id TEXT PRIMARY KEY,
  seller_id TEXT NOT NULL,
  currency CHAR(3) NOT NULL,
  amount_minor BIGINT NOT NULL CHECK (amount_minor >= 0),
  release_at TIMESTAMPTZ NOT NULL,
  released_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS pending_releases_due_idx ON pending_releases(release_at) WHERE released_at IS NULL;
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='ledger_entries_entry_type_check'
                 AND pg_get_constraintdef(oid) LIKE '%REVERSAL%') THEN
    ALTER TABLE ledger_entries DROP CONSTRAINT IF EXISTS ledger_entries_entry_type_check;
    ALTER TABLE ledger_entries ADD CONSTRAINT ledger_entries_entry_type_check
      CHECK (entry_type IN ('SALE_PAYABLE','CORRECTION','PAYOUT','RELEASE','REVERSAL'));
  END IF;
END $$;
