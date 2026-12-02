-- Align inbox storage with the lifecycle FSM, compare-and-swap, fencing,
-- sequential convoy, and payload-fingerprint requirements.
-- Requires PostgreSQL 11+ for the built-in sha256(bytea) function.
-- Keep the transition list below synchronized with contracts/lifecycle_fsm.go.

ALTER TABLE inbox_events
    ADD COLUMN payload_digest TEXT,
    ADD COLUMN raw_payload_bytes BYTEA,
    ADD COLUMN ordering_key TEXT,
    ADD COLUMN fencing_token BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN version BIGINT NOT NULL DEFAULT 1;

-- The v1 schema retained JSONB but not the original request bytes. For rows
-- already present, preserve a deterministic byte representation of JSONB;
-- new ingress writes must store the exact source bytes and their SHA-256.
UPDATE inbox_events
SET raw_payload_bytes = convert_to(raw_payload::text, 'UTF8'),
    payload_digest = encode(sha256(convert_to(raw_payload::text, 'UTF8')), 'hex');

ALTER TABLE inbox_events
    ALTER COLUMN payload_digest SET NOT NULL,
    ALTER COLUMN raw_payload_bytes SET NOT NULL,
    ADD CONSTRAINT inbox_events_status_check CHECK (status IN (
        'RECEIVED',
        'ACCEPTED',
        'REJECTED',
        'QUEUED',
        'PROCESSING',
        'SUBMITTED',
        'POSTED',
        'RETRY_WAIT',
        'TERMINAL_FAILED',
        'ENGINE_REJECTED',
        'RECONCILIATION_REQUIRED'
    )),
    ADD CONSTRAINT inbox_events_fencing_token_nonnegative CHECK (fencing_token >= 0),
    ADD CONSTRAINT inbox_events_version_positive CHECK (version >= 1);

COMMENT ON COLUMN inbox_events.payload_digest IS
    'Lowercase hexadecimal SHA-256 of raw_payload_bytes; migrated v1 rows use canonical JSONB text bytes because original request bytes were not retained.';
COMMENT ON COLUMN inbox_events.raw_payload_bytes IS
    'Exact source request bytes for newly ingested events; migrated v1 rows contain UTF-8 bytes of canonical JSONB text.';
COMMENT ON COLUMN inbox_events.ordering_key IS
    'Optional logical FIFO key for Sequential Convoy; lifecycle queries must enforce one active event per key.';
COMMENT ON COLUMN inbox_events.fencing_token IS
    'Monotonically increasing worker fencing token, initialized to zero before the first claim.';
COMMENT ON COLUMN inbox_events.version IS
    'Compare-and-swap version; starts at one and increments on lifecycle updates.';
COMMENT ON COLUMN inbox_events.status IS
    'Must match contracts.EventStatus: RECEIVED, ACCEPTED, REJECTED, QUEUED, PROCESSING, SUBMITTED, POSTED, RETRY_WAIT, TERMINAL_FAILED, ENGINE_REJECTED, RECONCILIATION_REQUIRED.';
COMMENT ON COLUMN inbox_events.lease_until IS
    'Canonical lease-expiry column name for this schema; no lease_expires_at alias is used.';

CREATE FUNCTION guard_inbox_event_status_transition()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.status IS NOT DISTINCT FROM OLD.status THEN
        RETURN NEW;
    END IF;

    IF NOT (
        (OLD.status = 'RECEIVED' AND NEW.status IN ('ACCEPTED', 'REJECTED'))
        OR (OLD.status = 'ACCEPTED' AND NEW.status = 'QUEUED')
        OR (OLD.status = 'QUEUED' AND NEW.status = 'PROCESSING')
        OR (OLD.status = 'PROCESSING' AND NEW.status IN ('SUBMITTED', 'RETRY_WAIT', 'TERMINAL_FAILED'))
        OR (OLD.status = 'SUBMITTED' AND NEW.status IN ('POSTED', 'RETRY_WAIT', 'RECONCILIATION_REQUIRED', 'ENGINE_REJECTED'))
        OR (OLD.status = 'RETRY_WAIT' AND NEW.status IN ('PROCESSING', 'TERMINAL_FAILED'))
        OR (OLD.status = 'RECONCILIATION_REQUIRED' AND NEW.status IN ('POSTED', 'RETRY_WAIT', 'ENGINE_REJECTED'))
        OR (OLD.status = 'TERMINAL_FAILED' AND NEW.status = 'QUEUED')
        OR (OLD.status = 'ENGINE_REJECTED' AND NEW.status = 'QUEUED')
    ) THEN
        RAISE EXCEPTION 'illegal inbox event status transition: % -> %', OLD.status, NEW.status
            USING ERRCODE = '23514', CONSTRAINT = 'inbox_events_status_transition_check';
    END IF;

    RETURN NEW;
END;
$$;

COMMENT ON FUNCTION guard_inbox_event_status_transition() IS
    'Mirrors contracts.CanTransition; update both maps together when EventStatus changes.';

CREATE TRIGGER inbox_events_status_transition_guard
    BEFORE UPDATE OF status ON inbox_events
    FOR EACH ROW
    EXECUTE FUNCTION guard_inbox_event_status_transition();

DROP INDEX IF EXISTS idx_inbox_events_status_retry;
CREATE INDEX idx_inbox_events_status_retry
    ON inbox_events (status, ordering_key, next_retry_at, received_at ASC)
    WHERE status IN ('ACCEPTED', 'QUEUED', 'RETRY_WAIT');

CREATE INDEX idx_inbox_events_ordering_key_active
    ON inbox_events (ordering_key, received_at ASC)
    WHERE ordering_key IS NOT NULL
      AND status NOT IN ('POSTED', 'REJECTED');

CREATE INDEX idx_inbox_events_lease_until
    ON inbox_events (lease_until, event_id)
    WHERE status = 'PROCESSING'
      AND lease_until IS NOT NULL;
