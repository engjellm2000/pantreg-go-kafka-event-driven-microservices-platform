-- SKIPPED: the recipient is in a domain reserved for testing and
-- documentation (RFC 2606 / RFC 6761), which can never receive mail. Load
-- tests and demos use such addresses; they are recorded, never sent.
ALTER TABLE email_deliveries DROP CONSTRAINT IF EXISTS email_deliveries_status_check;
ALTER TABLE email_deliveries ADD CONSTRAINT email_deliveries_status_check
  CHECK (status IN ('QUEUED','SENDING','SENT','FAILED','DEAD','SKIPPED'));
