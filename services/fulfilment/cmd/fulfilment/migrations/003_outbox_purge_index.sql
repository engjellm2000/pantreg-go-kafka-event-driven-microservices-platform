-- The relay purges published events older than OUTBOX_RETENTION_HOURS every
-- 10 minutes. Without this index each purge read the whole outbox, which
-- holds the full retention window (millions of rows at production traffic).
-- On a large existing table, build it first with CREATE INDEX CONCURRENTLY
-- (same name); this statement is then a no-op.
CREATE INDEX IF NOT EXISTS outbox_published_idx ON outbox (published_at) WHERE published_at IS NOT NULL;
