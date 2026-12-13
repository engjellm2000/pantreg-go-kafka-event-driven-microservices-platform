-- The status a listing had when its seller was suspended, so reinstating
-- the seller puts each listing back where it was. An admin suspending one
-- listing leaves this empty: that listing stays suspended.
ALTER TABLE products ADD COLUMN IF NOT EXISTS suspended_from_status TEXT;
-- Listings suspended before this column existed cannot be told apart from
-- admin suspensions; on reinstatement they go back to review, not straight
-- to the shop window.
UPDATE products SET suspended_from_status='PENDING_REVIEW' WHERE listing_status='SUSPENDED' AND suspended_from_status IS NULL;
