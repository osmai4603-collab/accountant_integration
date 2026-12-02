-- Roll back P5. Refuse to destroy UFIS governance or derivation records that
-- did not exist before P5, and restore the P4 lifecycle guard exactly.

DO $$
DECLARE
    table_name TEXT;
    has_rows   BOOLEAN;
BEGIN
    IF EXISTS (
        SELECT 1
          FROM inbox_events
         WHERE status IN ('NO_FINANCIAL_IMPACT', 'PARTIALLY_POSTED')
    ) THEN
        RAISE EXCEPTION 'cannot roll back P5: inbox_events contains P5 lifecycle statuses';
    END IF;

    FOREACH table_name IN ARRAY ARRAY[
        'derived_financial_events',
        'derivation_decisions',
        'ufis_accounting_mappings',
        'ufis_financial_rules',
        'ufis_financial_events_catalog',
        'ufis_knowledge_releases'
    ] LOOP
        IF to_regclass(current_schema() || '.' || table_name) IS NOT NULL THEN
            EXECUTE format('SELECT EXISTS (SELECT 1 FROM %I)', table_name) INTO has_rows;
            IF has_rows THEN
                RAISE EXCEPTION 'cannot roll back P5: % contains data', table_name;
            END IF;
        END IF;
    END LOOP;
END $$;

DROP TRIGGER IF EXISTS inbox_events_no_financial_impact_evidence ON inbox_events;
DROP FUNCTION IF EXISTS enforce_no_financial_impact_evidence();

DROP TABLE IF EXISTS derived_financial_events;
DROP TABLE IF EXISTS derivation_decisions;
DROP TABLE IF EXISTS ufis_accounting_mappings;
DROP TABLE IF EXISTS ufis_financial_rules;
DROP TABLE IF EXISTS ufis_financial_events_catalog;
DROP TABLE IF EXISTS ufis_knowledge_releases;
DROP FUNCTION IF EXISTS ufis_reject_effective_overlap();

ALTER TABLE inbox_events
    DROP CONSTRAINT IF EXISTS inbox_events_status_check;
ALTER TABLE inbox_events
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
    ));

COMMENT ON COLUMN inbox_events.status IS
    'Must match contracts.EventStatus: RECEIVED, ACCEPTED, REJECTED, QUEUED, PROCESSING, SUBMITTED, POSTED, RETRY_WAIT, TERMINAL_FAILED, ENGINE_REJECTED, RECONCILIATION_REQUIRED.';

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

COMMENT ON FUNCTION guard_inbox_event_status_transition() IS
    'Mirrors contracts.CanTransition; update both maps together when EventStatus changes.';
