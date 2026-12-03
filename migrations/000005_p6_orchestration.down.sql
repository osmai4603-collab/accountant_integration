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
ALTER TABLE derived_financial_events DROP CONSTRAINT derived_financial_events_posting_policy_check;
ALTER TABLE derived_financial_events DROP COLUMN posting_policy;
ALTER TABLE derived_financial_events DROP COLUMN posting_set_id;
ALTER TABLE derived_financial_events DROP CONSTRAINT derived_financial_events_derived_status_check;
ALTER TABLE derived_financial_events ADD CONSTRAINT derived_financial_events_derived_status_check
    CHECK (derived_status IN ('PENDING', 'SUBMITTED', 'POSTED', 'DEFERRED', 'FAILED', 'REVERSED'));
