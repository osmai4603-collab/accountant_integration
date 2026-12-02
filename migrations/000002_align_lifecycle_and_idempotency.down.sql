-- Refuse rollback when P2+ has stored data that v1 cannot reconstruct.
-- The backfilled representation and initial counter defaults remain safe to drop.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
          FROM inbox_events
         WHERE raw_payload_bytes IS DISTINCT FROM convert_to(raw_payload::text, 'UTF8')
            OR payload_digest IS DISTINCT FROM encode(sha256(convert_to(raw_payload::text, 'UTF8')), 'hex')
            OR ordering_key IS NOT NULL
            OR fencing_token <> 0
            OR version <> 1
    ) THEN
        RAISE EXCEPTION 'cannot roll back P1 metadata: new runtime data must be backed up or migrated first';
    END IF;
END $$;

DROP TRIGGER IF EXISTS inbox_events_status_transition_guard ON inbox_events;
DROP FUNCTION IF EXISTS guard_inbox_event_status_transition();

DROP INDEX IF EXISTS idx_inbox_events_status_retry;
DROP INDEX IF EXISTS idx_inbox_events_ordering_key_active;
DROP INDEX IF EXISTS idx_inbox_events_lease_until;

ALTER TABLE inbox_events
    DROP CONSTRAINT IF EXISTS inbox_events_status_check,
    DROP CONSTRAINT IF EXISTS inbox_events_fencing_token_nonnegative,
    DROP CONSTRAINT IF EXISTS inbox_events_version_positive;

COMMENT ON COLUMN inbox_events.lease_until IS NULL;

ALTER TABLE inbox_events
    DROP COLUMN IF EXISTS version,
    DROP COLUMN IF EXISTS fencing_token,
    DROP COLUMN IF EXISTS ordering_key,
    DROP COLUMN IF EXISTS raw_payload_bytes,
    DROP COLUMN IF EXISTS payload_digest;

CREATE INDEX IF NOT EXISTS idx_inbox_events_status_retry
    ON inbox_events (status, next_retry_at)
    WHERE status IN ('ACCEPTED', 'QUEUED', 'RETRY_WAIT');
