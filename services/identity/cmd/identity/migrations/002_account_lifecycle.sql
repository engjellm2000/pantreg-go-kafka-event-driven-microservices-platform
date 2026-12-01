-- Password reset, account deletion, admin MFA and role audit.
CREATE TABLE IF NOT EXISTS password_reset_tokens (
  token_hash BYTEA PRIMARY KEY,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at TIMESTAMPTZ NOT NULL,
  used_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS password_reset_tokens_user_idx ON password_reset_tokens(user_id) WHERE used_at IS NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;
-- False for accounts created through a social provider (random password).
ALTER TABLE users ADD COLUMN IF NOT EXISTS password_set BOOLEAN NOT NULL DEFAULT TRUE;
UPDATE users u SET password_set=FALSE WHERE EXISTS (SELECT 1 FROM oauth_identities o WHERE o.user_id=u.id)
  AND u.created_at >= (SELECT min(created_at) FROM oauth_identities o WHERE o.user_id=u.id) - interval '1 second';
ALTER TABLE users ADD COLUMN IF NOT EXISTS mfa_secret_sealed TEXT;
ALTER TABLE users ADD COLUMN IF NOT EXISTS mfa_pending_sealed TEXT;
ALTER TABLE users ADD COLUMN IF NOT EXISTS mfa_last_step BIGINT NOT NULL DEFAULT -1;
ALTER TABLE users ADD COLUMN IF NOT EXISTS mfa_enabled_at TIMESTAMPTZ;
CREATE TABLE IF NOT EXISTS role_audit (
  id TEXT PRIMARY KEY,
  actor_id TEXT NOT NULL,
  target_user_id TEXT NOT NULL,
  role_name TEXT NOT NULL,
  action TEXT NOT NULL CHECK (action IN ('GRANT','REVOKE')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- Expired credentials are pruned by the maintenance loop.
CREATE INDEX IF NOT EXISTS sessions_expiry_idx ON sessions(expires_at);
CREATE INDEX IF NOT EXISTS verification_tokens_expiry_idx ON verification_tokens(expires_at);
