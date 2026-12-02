-- P4 reliability, reconciliation, and governance additions.

ALTER TABLE connected_systems
    ADD COLUMN IF NOT EXISTS notification_url TEXT;
ALTER TABLE inbox_events
    ADD COLUMN IF NOT EXISTS retry_attempt INT NOT NULL DEFAULT 0;

ALTER TABLE dead_letter_events
    ADD COLUMN IF NOT EXISTS failure_class TEXT NOT NULL DEFAULT 'unknown',
    ADD COLUMN IF NOT EXISTS failure_code TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS failure_message TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS attempt_history JSONB NOT NULL DEFAULT '[]'::jsonb;

ALTER TABLE dead_letter_events
    DROP CONSTRAINT IF EXISTS dead_letter_events_event_id_fkey;
ALTER TABLE dead_letter_events
    ADD CONSTRAINT dead_letter_events_event_id_fkey
    FOREIGN KEY (event_id) REFERENCES inbox_events(event_id) ON DELETE RESTRICT;

ALTER TABLE engine_submissions
    ADD COLUMN IF NOT EXISTS amount NUMERIC(20, 6),
    ADD COLUMN IF NOT EXISTS currency TEXT;

ALTER TABLE reconciliation_runs
    ADD COLUMN IF NOT EXISTS tenant_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS currency TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS source_count INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS integration_count INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS posted_count INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS source_amount NUMERIC(20, 6) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS integration_amount NUMERIC(20, 6) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS engine_amount NUMERIC(20, 6) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS source_summary JSONB NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE reconciliation_items
    ADD COLUMN IF NOT EXISTS evidence_reference TEXT,
    ADD COLUMN IF NOT EXISTS integration_status TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS engine_entry_id TEXT,
    ADD COLUMN IF NOT EXISTS engine_amount NUMERIC(20, 6);

ALTER TABLE audit_records
    ADD COLUMN IF NOT EXISTS actor_role TEXT NOT NULL DEFAULT 'unknown',
    ADD COLUMN IF NOT EXISTS correlation_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS before_state JSONB,
    ADD COLUMN IF NOT EXISTS after_state JSONB,
    ADD COLUMN IF NOT EXISTS previous_hash TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS record_hash TEXT NOT NULL DEFAULT '';

ALTER TABLE outbox_messages
    ADD COLUMN IF NOT EXISTS idempotency_key TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS signature TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS lease_owner TEXT,
    ADD COLUMN IF NOT EXISTS lease_until TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS last_error_code TEXT NOT NULL DEFAULT '';
UPDATE outbox_messages
SET idempotency_key='legacy:' || id::text
WHERE idempotency_key='';

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='inbox_events'::regclass AND conname='inbox_events_retry_attempt_nonnegative') THEN
        ALTER TABLE inbox_events ADD CONSTRAINT inbox_events_retry_attempt_nonnegative CHECK (retry_attempt >= 0);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='dead_letter_events'::regclass AND conname='dead_letter_attempt_count_nonnegative') THEN
        ALTER TABLE dead_letter_events ADD CONSTRAINT dead_letter_attempt_count_nonnegative CHECK (attempt_count >= 0);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='dead_letter_events'::regclass AND conname='dead_letter_attempt_history_array') THEN
        ALTER TABLE dead_letter_events ADD CONSTRAINT dead_letter_attempt_history_array CHECK (jsonb_typeof(attempt_history)='array');
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='outbox_messages'::regclass AND conname='outbox_messages_status_check') THEN
        ALTER TABLE outbox_messages ADD CONSTRAINT outbox_messages_status_check CHECK (status IN ('PENDING','PROCESSING','RETRY_WAIT','DELIVERED'));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='reconciliation_items'::regclass AND conname='reconciliation_items_status_check') THEN
        ALTER TABLE reconciliation_items ADD CONSTRAINT reconciliation_items_status_check CHECK (status IN ('OPEN','RESOLVED'));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='reconciliation_items'::regclass AND conname='reconciliation_items_discrepancy_type_check') THEN
        ALTER TABLE reconciliation_items ADD CONSTRAINT reconciliation_items_discrepancy_type_check
            CHECK (discrepancy_type IN ('MISSING','DUPLICATE','DELAYED','REJECTED','VALUE_MISMATCH'));
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_outbox_pending
    ON outbox_messages (status, next_retry_at, created_at)
    WHERE status IN ('PENDING', 'RETRY_WAIT');
CREATE UNIQUE INDEX IF NOT EXISTS idx_outbox_idempotency
    ON outbox_messages (destination, idempotency_key);
CREATE UNIQUE INDEX IF NOT EXISTS idx_audit_tenant_hash
    ON audit_records (tenant_id, record_hash) WHERE record_hash <> '';
CREATE INDEX IF NOT EXISTS idx_reconciliation_items_open
    ON reconciliation_items (run_id, status) WHERE status='OPEN';

CREATE OR REPLACE FUNCTION guard_inbox_event_status_transition()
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
        OR (OLD.status = 'SUBMITTED' AND NEW.status IN ('POSTED', 'RETRY_WAIT', 'TERMINAL_FAILED', 'RECONCILIATION_REQUIRED', 'ENGINE_REJECTED'))
        OR (OLD.status = 'RETRY_WAIT' AND NEW.status IN ('PROCESSING', 'TERMINAL_FAILED'))
        OR (OLD.status = 'RECONCILIATION_REQUIRED' AND NEW.status IN ('POSTED', 'RETRY_WAIT', 'TERMINAL_FAILED', 'ENGINE_REJECTED'))
        OR (OLD.status = 'TERMINAL_FAILED' AND NEW.status IN ('QUEUED', 'POSTED'))
        OR (OLD.status = 'ENGINE_REJECTED' AND NEW.status IN ('QUEUED', 'POSTED'))
    ) THEN
        RAISE EXCEPTION 'illegal inbox event status transition: % -> %', OLD.status, NEW.status
            USING ERRCODE = '23514', CONSTRAINT = 'inbox_events_status_transition_check';
    END IF;
    RETURN NEW;
END;
$$;

CREATE OR REPLACE FUNCTION reject_append_only_mutation() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION '% is append-only; % is prohibited', TG_TABLE_NAME, TG_OP
        USING ERRCODE = '55000';
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS audit_records_append_only ON audit_records;
CREATE TRIGGER audit_records_append_only
    BEFORE UPDATE OR DELETE ON audit_records
    FOR EACH ROW EXECUTE FUNCTION reject_append_only_mutation();

DROP TRIGGER IF EXISTS dead_letter_events_no_delete ON dead_letter_events;
CREATE TRIGGER dead_letter_events_no_delete
    BEFORE DELETE ON dead_letter_events
    FOR EACH ROW EXECUTE FUNCTION reject_append_only_mutation();

DROP TRIGGER IF EXISTS event_processing_attempts_append_only ON event_processing_attempts;
CREATE TRIGGER event_processing_attempts_append_only
    BEFORE UPDATE OR DELETE ON event_processing_attempts
    FOR EACH ROW EXECUTE FUNCTION reject_append_only_mutation();
