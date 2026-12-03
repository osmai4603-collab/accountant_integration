-- P6 orchestration evidence and ADQ-07 posting-set lifecycle.

CREATE TABLE ufis_derivation_plans (
    id UUID PRIMARY KEY,
    operational_event_type TEXT NOT NULL,
    scope_type TEXT NOT NULL CHECK (scope_type IN ('GLOBAL','TENANT','COMPANY')),
    tenant_id TEXT,
    company_id UUID,
    rule_id TEXT NOT NULL,
    rule_version TEXT NOT NULL,
    reason_code TEXT NOT NULL,
    knowledge_release_id UUID NOT NULL REFERENCES ufis_knowledge_releases(id) ON DELETE RESTRICT,
    posting_policy TEXT NOT NULL CHECK (posting_policy IN ('ATOMIC','INDEPENDENT')),
    derivative_specs JSONB NOT NULL,
    effective_from TIMESTAMPTZ NOT NULL,
    effective_to TIMESTAMPTZ,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (btrim(operational_event_type) <> '' AND btrim(rule_id) <> '' AND btrim(rule_version) <> '' AND btrim(reason_code) <> ''),
    CHECK ((scope_type='GLOBAL' AND tenant_id IS NULL AND company_id IS NULL)
        OR (scope_type='TENANT' AND tenant_id IS NOT NULL AND company_id IS NULL)
        OR (scope_type='COMPANY' AND tenant_id IS NOT NULL AND company_id IS NOT NULL)),
    CHECK (jsonb_typeof(derivative_specs)='array'),
    CHECK (effective_to IS NULL OR effective_from < effective_to)
);
CREATE INDEX idx_ufis_derivation_plans_lookup ON ufis_derivation_plans(operational_event_type, effective_from DESC) WHERE is_active;

ALTER TABLE derived_financial_events
    DROP CONSTRAINT IF EXISTS derived_financial_events_derived_status_check;
ALTER TABLE derived_financial_events
    ADD CONSTRAINT derived_financial_events_derived_status_check CHECK (
        derived_status IN ('PENDING', 'SUBMITTED', 'POSTED', 'DEFERRED', 'NOT_APPLICABLE', 'FAILED', 'REVERSED')
    );
ALTER TABLE derived_financial_events
    ADD COLUMN IF NOT EXISTS posting_set_id UUID,
    ADD COLUMN IF NOT EXISTS posting_policy TEXT;
ALTER TABLE derived_financial_events
    ADD CONSTRAINT derived_financial_events_posting_policy_check
    CHECK (posting_policy IS NULL OR posting_policy IN ('ATOMIC', 'INDEPENDENT'));

CREATE TABLE derived_rule_evaluations (
    id UUID PRIMARY KEY,
    derived_event_id UUID NOT NULL REFERENCES derived_financial_events(derived_event_id) ON DELETE RESTRICT,
    outcome TEXT NOT NULL CHECK (outcome IN ('ELIGIBLE', 'DEFERRED', 'NOT_APPLICABLE')),
    reason_code TEXT NOT NULL,
    rule_id TEXT NOT NULL,
    rule_version TEXT NOT NULL,
    knowledge_release_id UUID NOT NULL REFERENCES ufis_knowledge_releases(id) ON DELETE RESTRICT,
    event_dictionary_version TEXT NOT NULL,
    data_dictionary_version TEXT NOT NULL,
    financial_rules_version TEXT NOT NULL,
    accounting_mapping_version TEXT NOT NULL,
    contract_schema_version TEXT NOT NULL,
    measured_currency TEXT NOT NULL DEFAULT '',
    measured_amount NUMERIC(38,12),
    evaluated_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT derived_rule_evaluations_one_per_child UNIQUE (derived_event_id),
    CONSTRAINT derived_rule_evaluations_evidence_check CHECK (
        btrim(reason_code) <> '' AND btrim(rule_id) <> '' AND btrim(rule_version) <> ''
        AND btrim(event_dictionary_version) <> '' AND btrim(data_dictionary_version) <> ''
        AND btrim(financial_rules_version) <> '' AND btrim(accounting_mapping_version) <> ''
        AND btrim(contract_schema_version) <> ''
        AND ((outcome = 'ELIGIBLE' AND measured_amount IS NOT NULL AND measured_currency ~ '^[A-Z]{3}$')
          OR (outcome <> 'ELIGIBLE' AND measured_amount IS NULL))
    )
);

CREATE TABLE posting_sets (
    id UUID PRIMARY KEY,
    parent_event_id TEXT NOT NULL REFERENCES inbox_events(event_id) ON DELETE RESTRICT,
    policy TEXT NOT NULL CHECK (policy IN ('ATOMIC', 'INDEPENDENT')),
    status TEXT NOT NULL CHECK (status IN ('PENDING', 'SUBMITTING', 'PARTIALLY_POSTED', 'COMPENSATING', 'POSTED', 'RECONCILIATION_REQUIRED', 'FAILED')),
    version BIGINT NOT NULL DEFAULT 1,
    fencing_token BIGINT NOT NULL DEFAULT 0 CHECK (fencing_token >= 0),
    failure_code TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(parent_event_id, id)
);

CREATE TABLE posting_set_members (
    posting_set_id UUID NOT NULL REFERENCES posting_sets(id) ON DELETE RESTRICT,
    derived_event_id UUID NOT NULL REFERENCES derived_financial_events(derived_event_id) ON DELETE RESTRICT,
    command_key TEXT NOT NULL,
    command_payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    mapping_id TEXT NOT NULL DEFAULT '',
    mapping_version TEXT NOT NULL DEFAULT '',
    rule_id TEXT NOT NULL DEFAULT '',
    rule_version TEXT NOT NULL DEFAULT '',
    knowledge_release_id UUID REFERENCES ufis_knowledge_releases(id) ON DELETE RESTRICT,
    engine_entry_id TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL CHECK (status IN ('PENDING', 'SUBMITTED', 'POSTED', 'DEFERRED', 'NOT_APPLICABLE', 'COMPENSATION_PENDING', 'COMPENSATED', 'FAILED', 'RECONCILIATION_REQUIRED')),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY(posting_set_id, command_key)
);

CREATE TABLE posting_set_attempts (
    id UUID PRIMARY KEY,
    posting_set_id UUID NOT NULL REFERENCES posting_sets(id) ON DELETE RESTRICT,
    derived_event_id UUID REFERENCES derived_financial_events(derived_event_id) ON DELETE RESTRICT,
    operation TEXT NOT NULL CHECK (operation IN ('SUBMIT', 'STATUS_LOOKUP', 'COMPENSATE')),
    idempotency_key TEXT NOT NULL,
    engine_entry_id TEXT NOT NULL DEFAULT '',
    result_status TEXT NOT NULL DEFAULT '',
    failure_code TEXT NOT NULL DEFAULT '',
    occurred_at TIMESTAMPTZ NOT NULL,
    UNIQUE(posting_set_id, idempotency_key)
);

CREATE INDEX idx_posting_sets_parent_status ON posting_sets(parent_event_id, status);
CREATE INDEX idx_posting_set_members_status ON posting_set_members(posting_set_id, status);
CREATE INDEX idx_posting_set_attempts_event ON posting_set_attempts(derived_event_id, occurred_at);

CREATE FUNCTION reject_append_only_evidence_mutation()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'P6 evidence rows are append-only: % on % is forbidden', TG_OP, TG_TABLE_NAME
        USING ERRCODE='55000';
END $$;

CREATE TRIGGER derived_rule_evaluations_append_only
    BEFORE UPDATE OR DELETE ON derived_rule_evaluations
    FOR EACH ROW EXECUTE FUNCTION reject_append_only_evidence_mutation();
CREATE TRIGGER posting_set_attempts_append_only
    BEFORE UPDATE OR DELETE ON posting_set_attempts
    FOR EACH ROW EXECUTE FUNCTION reject_append_only_evidence_mutation();

CREATE FUNCTION enforce_posting_member_evidence_immutable()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.posting_set_id IS DISTINCT FROM NEW.posting_set_id
       OR OLD.derived_event_id IS DISTINCT FROM NEW.derived_event_id
       OR OLD.command_key IS DISTINCT FROM NEW.command_key
       OR OLD.command_payload IS DISTINCT FROM NEW.command_payload
       OR OLD.mapping_id IS DISTINCT FROM NEW.mapping_id
       OR OLD.mapping_version IS DISTINCT FROM NEW.mapping_version
       OR OLD.rule_id IS DISTINCT FROM NEW.rule_id
       OR OLD.rule_version IS DISTINCT FROM NEW.rule_version
       OR OLD.knowledge_release_id IS DISTINCT FROM NEW.knowledge_release_id THEN
        RAISE EXCEPTION 'posting-set command evidence is immutable'
            USING ERRCODE='55000';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER posting_set_members_evidence_immutable
    BEFORE UPDATE ON posting_set_members
    FOR EACH ROW EXECUTE FUNCTION enforce_posting_member_evidence_immutable();

CREATE OR REPLACE FUNCTION enforce_no_financial_impact_evidence()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE child_count BIGINT;
DECLARE non_applicable_count BIGINT;
BEGIN
    IF NEW.status = 'NO_FINANCIAL_IMPACT' THEN
        IF EXISTS (SELECT 1 FROM derivation_decisions d
                    WHERE d.parent_event_id=NEW.event_id AND d.outcome='NO_FINANCIAL_IMPACT') THEN
            RETURN NEW;
        END IF;
        SELECT count(*), count(*) FILTER (WHERE derived_status='NOT_APPLICABLE')
          INTO child_count, non_applicable_count
          FROM derived_financial_events WHERE parent_event_id=NEW.event_id;
        IF child_count = 0 OR child_count <> non_applicable_count OR EXISTS (
            SELECT 1 FROM derived_financial_events e
             LEFT JOIN derived_rule_evaluations r USING (derived_event_id)
             WHERE e.parent_event_id=NEW.event_id AND (r.id IS NULL OR r.outcome <> 'NOT_APPLICABLE')
        ) THEN
            RAISE EXCEPTION 'NO_FINANCIAL_IMPACT requires a zero derivation decision or all child evaluations NOT_APPLICABLE'
                USING ERRCODE='23514', CONSTRAINT='inbox_events_no_financial_impact_evidence';
        END IF;
    END IF;
    RETURN NEW;
END $$;

COMMENT ON TABLE derived_rule_evaluations IS 'Append-only rule evidence for each derived event under P6.';
COMMENT ON TABLE posting_sets IS 'ADQ-07 parent posting group and recovery state.';
