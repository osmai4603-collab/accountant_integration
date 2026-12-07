DROP INDEX IF EXISTS idx_inbox_events_convoy_bypassed;
ALTER TABLE inbox_events
    DROP COLUMN IF EXISTS convoy_bypass_reason,
    DROP COLUMN IF EXISTS convoy_bypassed_at;
