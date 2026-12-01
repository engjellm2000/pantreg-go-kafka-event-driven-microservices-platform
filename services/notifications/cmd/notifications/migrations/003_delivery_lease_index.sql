-- The delivery loop recovers expired SENDING leases before every batch.
-- Without an index that check scanned the whole table, which keeps every
-- email ever sent.
CREATE INDEX IF NOT EXISTS email_deliveries_sending_lease_idx
  ON email_deliveries(lease_until) WHERE status = 'SENDING';
