-- Refuse rollback if P6 orchestration evidence exists.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM posting_set_attempts) OR EXISTS (SELECT 1 FROM posting_set_members)
       OR EXISTS (SELECT 1 FROM posting_sets) OR EXISTS (SELECT 1 FROM derived_rule_evaluations) THEN
        RAISE EXCEPTION 'cannot roll back P6 orchestration migration while posting evidence exists';
    END IF;
END $$;

DROP TABLE posting_set_attempts;
DROP TABLE posting_set_members;
DROP TABLE posting_sets;
DROP TABLE derived_rule_evaluations;
DROP TABLE ufis_derivation_plans;
DROP FUNCTION reject_append_only_evidence_mutation();
DROP FUNCTION enforce_posting_member_evidence_immutable();
ALTER TABLE derived_financial_events DROP CONSTRAINT derived_financial_events_posting_policy_check;
ALTER TABLE derived_financial_events DROP COLUMN posting_policy;
ALTER TABLE derived_financial_events DROP COLUMN posting_set_id;
ALTER TABLE derived_financial_events DROP CONSTRAINT derived_financial_events_derived_status_check;
ALTER TABLE derived_financial_events ADD CONSTRAINT derived_financial_events_derived_status_check
    CHECK (derived_status IN ('PENDING', 'SUBMITTED', 'POSTED', 'DEFERRED', 'FAILED', 'REVERSED'));

CREATE OR REPLACE FUNCTION enforce_no_financial_impact_evidence()
RETURNS TRIGGER
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.status = 'NO_FINANCIAL_IMPACT' AND NOT EXISTS (
        SELECT 1 FROM derivation_decisions d
        WHERE d.parent_event_id=NEW.event_id AND d.outcome='NO_FINANCIAL_IMPACT'
    ) THEN
        RAISE EXCEPTION 'NO_FINANCIAL_IMPACT requires a derivation decision with rule, version, reason, and knowledge release'
            USING ERRCODE='23514', CONSTRAINT='inbox_events_no_financial_impact_evidence';
    END IF;
    RETURN NEW;
END $$;
