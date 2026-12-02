DROP TRIGGER IF EXISTS event_processing_attempts_append_only ON event_processing_attempts;
DROP TRIGGER IF EXISTS dead_letter_events_no_delete ON dead_letter_events;
DROP TRIGGER IF EXISTS audit_records_append_only ON audit_records;
DROP FUNCTION IF EXISTS reject_append_only_mutation();

ALTER TABLE inbox_events DROP CONSTRAINT IF EXISTS inbox_events_retry_attempt_nonnegative;
ALTER TABLE dead_letter_events
    DROP CONSTRAINT IF EXISTS dead_letter_attempt_count_nonnegative,
    DROP CONSTRAINT IF EXISTS dead_letter_attempt_history_array;
ALTER TABLE outbox_messages DROP CONSTRAINT IF EXISTS outbox_messages_status_check;
ALTER TABLE reconciliation_items
    DROP CONSTRAINT IF EXISTS reconciliation_items_status_check,
    DROP CONSTRAINT IF EXISTS reconciliation_items_discrepancy_type_check;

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

DROP INDEX IF EXISTS idx_reconciliation_items_open;
DROP INDEX IF EXISTS idx_outbox_pending;
DROP INDEX IF EXISTS idx_outbox_idempotency;
DROP INDEX IF EXISTS idx_audit_tenant_hash;

ALTER TABLE outbox_messages
    DROP COLUMN IF EXISTS last_error_code,
    DROP COLUMN IF EXISTS lease_until,
    DROP COLUMN IF EXISTS lease_owner,
    DROP COLUMN IF EXISTS signature,
    DROP COLUMN IF EXISTS idempotency_key;
ALTER TABLE audit_records
    DROP COLUMN IF EXISTS record_hash,
    DROP COLUMN IF EXISTS previous_hash,
    DROP COLUMN IF EXISTS after_state,
    DROP COLUMN IF EXISTS before_state,
    DROP COLUMN IF EXISTS correlation_id,
    DROP COLUMN IF EXISTS actor_role;
ALTER TABLE reconciliation_items DROP COLUMN IF EXISTS evidence_reference;
ALTER TABLE reconciliation_items
    DROP COLUMN IF EXISTS engine_amount,
    DROP COLUMN IF EXISTS engine_entry_id,
    DROP COLUMN IF EXISTS integration_status;
ALTER TABLE reconciliation_runs
    DROP COLUMN IF EXISTS source_summary,
    DROP COLUMN IF EXISTS engine_amount,
    DROP COLUMN IF EXISTS integration_amount,
    DROP COLUMN IF EXISTS source_amount,
    DROP COLUMN IF EXISTS posted_count,
    DROP COLUMN IF EXISTS integration_count,
    DROP COLUMN IF EXISTS source_count,
    DROP COLUMN IF EXISTS currency,
    DROP COLUMN IF EXISTS tenant_id;
ALTER TABLE engine_submissions
    DROP COLUMN IF EXISTS currency,
    DROP COLUMN IF EXISTS amount;

ALTER TABLE dead_letter_events
    DROP CONSTRAINT IF EXISTS dead_letter_events_event_id_fkey;
ALTER TABLE dead_letter_events
    ADD CONSTRAINT dead_letter_events_event_id_fkey
    FOREIGN KEY (event_id) REFERENCES inbox_events(event_id) ON DELETE CASCADE;
ALTER TABLE dead_letter_events
    DROP COLUMN IF EXISTS attempt_history,
    DROP COLUMN IF EXISTS failure_message,
    DROP COLUMN IF EXISTS failure_code,
    DROP COLUMN IF EXISTS failure_class;
ALTER TABLE connected_systems DROP COLUMN IF EXISTS notification_url;
ALTER TABLE inbox_events DROP COLUMN IF EXISTS retry_attempt;
