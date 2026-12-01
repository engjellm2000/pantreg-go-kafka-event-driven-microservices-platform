-- Why a refund is owed (e.g. a received return), shown in reconciliation.
ALTER TABLE payments ADD COLUMN IF NOT EXISTS refund_due_reason TEXT;
