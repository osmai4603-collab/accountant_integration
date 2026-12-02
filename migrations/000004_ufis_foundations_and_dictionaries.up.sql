-- P5: UFIS foundations, versioned dictionaries, derivation decisions, and
-- derived financial events (0 / 1 / N). Requires PostgreSQL 11+ for the
-- built-in sha256(bytea) function. No extension is required: temporal overlap
-- is prevented by a trigger using transaction-scoped advisory locks.
--
-- Keep the lifecycle lists in this file synchronized with
-- contracts/lifecycle_fsm.go and contracts/envelope.go.

-- ---------------------------------------------------------------------------
-- 1. KnowledgeRelease: one row pins the five dictionary versions together.
-- ---------------------------------------------------------------------------
CREATE TABLE ufis_knowledge_releases (
    id                          UUID PRIMARY KEY,
    release_code                TEXT NOT NULL,
    event_dictionary_version    TEXT NOT NULL,
    data_dictionary_version     TEXT NOT NULL,
    financial_rules_version     TEXT NOT NULL,
    accounting_mapping_version  TEXT NOT NULL,
    contract_schema_version     TEXT NOT NULL,
    scope_type                  TEXT NOT NULL CHECK (scope_type IN ('GLOBAL', 'TENANT', 'COMPANY')),
    tenant_id                   TEXT,
    company_id                  UUID,
    effective_from              TIMESTAMPTZ NOT NULL,
    effective_to                TIMESTAMPTZ,
    is_active                   BOOLEAN NOT NULL DEFAULT TRUE,
    created_by                  TEXT NOT NULL,
    approved_by                 TEXT NOT NULL,
    created_at                  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    approved_at                 TIMESTAMPTZ,
    CONSTRAINT ufis_knowledge_releases_scope_shape CHECK (
        (scope_type = 'GLOBAL'  AND tenant_id IS NULL     AND company_id IS NULL)
        OR (scope_type = 'TENANT'  AND tenant_id IS NOT NULL AND company_id IS NULL)
        OR (scope_type = 'COMPANY' AND tenant_id IS NOT NULL AND company_id IS NOT NULL)
    ),
    CONSTRAINT ufis_knowledge_releases_window CHECK (
        effective_to IS NULL OR effective_to > effective_from
    ),
    CONSTRAINT ufis_knowledge_releases_release_code_not_blank CHECK (btrim(release_code) <> ''),
    CONSTRAINT ufis_knowledge_releases_versions_not_blank CHECK (
        btrim(event_dictionary_version) <> ''
        AND btrim(data_dictionary_version) <> ''
        AND btrim(financial_rules_version) <> ''
        AND btrim(accounting_mapping_version) <> ''
        AND btrim(contract_schema_version) <> ''
    )
);

-- ---------------------------------------------------------------------------
-- 2. Versioned dictionaries (Events catalog + Rules + Mapping). Data
--    Dictionary lives in code/JSON (ADQ-03a); only its version is recorded in
--    KnowledgeRelease. The events catalog is a searchable registry mirroring
--    the code-defined event dictionary; code/JSON remains the source of truth.
-- ---------------------------------------------------------------------------
CREATE TABLE ufis_financial_events_catalog (
    id                    UUID PRIMARY KEY,
    financial_event_code  TEXT NOT NULL,
    version               TEXT NOT NULL,
    name_ar               TEXT NOT NULL,
    name_en               TEXT NOT NULL,
    description           TEXT NOT NULL,
    classification        TEXT NOT NULL,
    allowed_cardinality   TEXT NOT NULL CHECK (allowed_cardinality IN ('0', '1', 'N', '0..1', '0..N', '1..N')),
    iso20022_reference    TEXT,
    xbrl_element_reference TEXT,
    scope_type            TEXT NOT NULL CHECK (scope_type IN ('GLOBAL', 'TENANT', 'COMPANY')),
    tenant_id             TEXT,
    company_id            UUID,
    knowledge_release_id  UUID REFERENCES ufis_knowledge_releases(id) ON DELETE RESTRICT,
    effective_from        TIMESTAMPTZ NOT NULL,
    effective_to          TIMESTAMPTZ,
    is_active             BOOLEAN NOT NULL DEFAULT TRUE,
    created_by            TEXT NOT NULL,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ufis_financial_events_catalog_scope_shape CHECK (
        (scope_type = 'GLOBAL'  AND tenant_id IS NULL     AND company_id IS NULL)
        OR (scope_type = 'TENANT'  AND tenant_id IS NOT NULL AND company_id IS NULL)
        OR (scope_type = 'COMPANY' AND tenant_id IS NOT NULL AND company_id IS NOT NULL)
    ),
    CONSTRAINT ufis_financial_events_catalog_window CHECK (
        effective_to IS NULL OR effective_to > effective_from
    ),
    CONSTRAINT ufis_financial_events_catalog_code_not_blank CHECK (btrim(financial_event_code) <> '')
);

CREATE TABLE ufis_financial_rules (
    id                    UUID PRIMARY KEY,
    rule_id               TEXT NOT NULL,
    version               TEXT NOT NULL,
    name_ar               TEXT NOT NULL,
    description           TEXT NOT NULL,
    event_code            TEXT NOT NULL,
    eligibility_predicate JSONB NOT NULL,
    recognition_basis     TEXT NOT NULL,
    measurement_basis     TEXT NOT NULL,
    reason_code           TEXT NOT NULL,
    outcome               TEXT NOT NULL CHECK (outcome IN ('NO_FINANCIAL_IMPACT', 'SINGLE_DERIVATION', 'MULTIPLE_DERIVATIONS')),
    reversal_policy       TEXT NOT NULL CHECK (reversal_policy IN ('COMPENSATE', 'REVERSE', 'NONE')),
    scope_type            TEXT NOT NULL CHECK (scope_type IN ('GLOBAL', 'TENANT', 'COMPANY')),
    tenant_id             TEXT,
    company_id            UUID,
    knowledge_release_id  UUID REFERENCES ufis_knowledge_releases(id) ON DELETE RESTRICT,
    effective_from        TIMESTAMPTZ NOT NULL,
    effective_to          TIMESTAMPTZ,
    is_active             BOOLEAN NOT NULL DEFAULT TRUE,
    created_by            TEXT NOT NULL,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ufis_financial_rules_scope_shape CHECK (
        (scope_type = 'GLOBAL'  AND tenant_id IS NULL     AND company_id IS NULL)
        OR (scope_type = 'TENANT'  AND tenant_id IS NOT NULL AND company_id IS NULL)
        OR (scope_type = 'COMPANY' AND tenant_id IS NOT NULL AND company_id IS NOT NULL)
    ),
    CONSTRAINT ufis_financial_rules_window CHECK (
        effective_to IS NULL OR effective_to > effective_from
    ),
    CONSTRAINT ufis_financial_rules_ids_not_blank CHECK (
        btrim(rule_id) <> '' AND btrim(version) <> '' AND btrim(reason_code) <> ''
    ),
    -- Rules decide recognition/eligibility; they must never embed account ids.
    CONSTRAINT ufis_financial_rules_no_account_refs CHECK (
        eligibility_predicate::text NOT LIKE '%account_id%'
        AND eligibility_predicate::text NOT LIKE '%gl_account%'
        AND eligibility_predicate::text NOT LIKE '%ledger_account%'
    )
);

CREATE TABLE ufis_accounting_mappings (
    id                    UUID PRIMARY KEY,
    mapping_id            TEXT NOT NULL,
    version               TEXT NOT NULL,
    financial_event_code  TEXT NOT NULL,
    name_ar               TEXT NOT NULL,
    description           TEXT NOT NULL,
    journal_template      JSONB NOT NULL,
    functional_currency   TEXT NOT NULL CHECK (functional_currency ~ '^[A-Z]{3}$'),
    exchange_rate_source  TEXT,
    scope_type            TEXT NOT NULL CHECK (scope_type IN ('GLOBAL', 'TENANT', 'COMPANY')),
    tenant_id             TEXT,
    company_id            UUID,
    knowledge_release_id  UUID REFERENCES ufis_knowledge_releases(id) ON DELETE RESTRICT,
    effective_from        TIMESTAMPTZ NOT NULL,
    effective_to          TIMESTAMPTZ,
    is_active             BOOLEAN NOT NULL DEFAULT TRUE,
    created_by            TEXT NOT NULL,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ufis_accounting_mappings_scope_shape CHECK (
        (scope_type = 'GLOBAL'  AND tenant_id IS NULL     AND company_id IS NULL)
        OR (scope_type = 'TENANT'  AND tenant_id IS NOT NULL AND company_id IS NULL)
        OR (scope_type = 'COMPANY' AND tenant_id IS NOT NULL AND company_id IS NOT NULL)
    ),
    CONSTRAINT ufis_accounting_mappings_window CHECK (
        effective_to IS NULL OR effective_to > effective_from
    ),
    CONSTRAINT ufis_accounting_mappings_ids_not_blank CHECK (
        btrim(mapping_id) <> '' AND btrim(version) <> '' AND btrim(financial_event_code) <> ''
    ),
    -- Mapping owns accounts; it must not embed recognition/eligibility rules.
    CONSTRAINT ufis_accounting_mappings_no_rule_refs CHECK (
        journal_template::text NOT LIKE '%eligibility_predicate%'
        AND journal_template::text NOT LIKE '%recognition_basis%'
    )
);

-- Version uniqueness within a scope. NULL company/tenant are normalized so the
-- index treats two GLOBAL rows as the same scope.
CREATE UNIQUE INDEX uq_ufis_knowledge_releases_code
    ON ufis_knowledge_releases (
        scope_type,
        COALESCE(tenant_id, ''),
        COALESCE(company_id, '00000000-0000-0000-0000-000000000000'::uuid),
        release_code
    );
CREATE UNIQUE INDEX uq_ufis_knowledge_releases_versions
    ON ufis_knowledge_releases (
        scope_type,
        COALESCE(tenant_id, ''),
        COALESCE(company_id, '00000000-0000-0000-0000-000000000000'::uuid),
        event_dictionary_version,
        data_dictionary_version,
        financial_rules_version,
        accounting_mapping_version,
        contract_schema_version
    );

CREATE UNIQUE INDEX uq_ufis_events_catalog_version
    ON ufis_financial_events_catalog (
        scope_type,
        COALESCE(tenant_id, ''),
        COALESCE(company_id, '00000000-0000-0000-0000-000000000000'::uuid),
        financial_event_code,
        version
    );
CREATE UNIQUE INDEX uq_ufis_financial_rules_version
    ON ufis_financial_rules (
        scope_type,
        COALESCE(tenant_id, ''),
        COALESCE(company_id, '00000000-0000-0000-0000-000000000000'::uuid),
        rule_id,
        version
    );
CREATE UNIQUE INDEX uq_ufis_accounting_mappings_version
    ON ufis_accounting_mappings (
        scope_type,
        COALESCE(tenant_id, ''),
        COALESCE(company_id, '00000000-0000-0000-0000-000000000000'::uuid),
        mapping_id,
        version
    );

CREATE INDEX idx_ufis_knowledge_releases_scope_window
    ON ufis_knowledge_releases (scope_type, tenant_id, company_id, effective_from);
CREATE INDEX idx_ufis_events_catalog_code
    ON ufis_financial_events_catalog (financial_event_code, is_active);
CREATE INDEX idx_ufis_financial_rules_code
    ON ufis_financial_rules (event_code, is_active);
CREATE INDEX idx_ufis_accounting_mappings_event
    ON ufis_accounting_mappings (financial_event_code, is_active);

-- Reject overlapping active effective-dated windows inside the same scope.
-- The advisory transaction lock serializes concurrent inserts for a scope,
-- avoiding the need for the btree_gist extension.
CREATE FUNCTION ufis_reject_effective_overlap()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    conflict_id UUID;
    scope_key   TEXT;
BEGIN
    IF NEW.effective_to IS NOT NULL AND NEW.effective_to <= NEW.effective_from THEN
        RAISE EXCEPTION '%: effective_to must be after effective_from', TG_TABLE_NAME
            USING ERRCODE = '23514', CONSTRAINT = TG_TABLE_NAME || '_effective_window_check';
    END IF;

    IF NEW.is_active THEN
        scope_key := TG_TABLE_NAME || ':' || NEW.scope_type || ':'
            || COALESCE(NEW.tenant_id, '') || ':' || COALESCE(NEW.company_id::text, '');
        PERFORM pg_advisory_xact_lock(hashtext('ufis_effective_window'), hashtext(scope_key));

        EXECUTE format(
            'SELECT t.id FROM %I t
              WHERE t.id <> $1
                AND t.is_active
                AND t.scope_type = $2
                AND t.tenant_id IS NOT DISTINCT FROM $3
                AND t.company_id IS NOT DISTINCT FROM $4
                AND tstzrange(t.effective_from, COALESCE(t.effective_to, ''infinity''::timestamptz), ''[)'')
                 && tstzrange($5, COALESCE($6, ''infinity''::timestamptz), ''[)'')
              LIMIT 1',
            TG_TABLE_NAME
        ) INTO conflict_id
        USING NEW.id, NEW.scope_type, NEW.tenant_id, NEW.company_id, NEW.effective_from, NEW.effective_to;

        IF conflict_id IS NOT NULL THEN
            RAISE EXCEPTION '%: effective window overlaps active record %', TG_TABLE_NAME, conflict_id
                USING ERRCODE = '23P01', CONSTRAINT = TG_TABLE_NAME || '_effective_window_excl';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER ufis_knowledge_releases_no_overlap
    BEFORE INSERT OR UPDATE ON ufis_knowledge_releases
    FOR EACH ROW EXECUTE FUNCTION ufis_reject_effective_overlap();
CREATE TRIGGER ufis_financial_events_catalog_no_overlap
    BEFORE INSERT OR UPDATE ON ufis_financial_events_catalog
    FOR EACH ROW EXECUTE FUNCTION ufis_reject_effective_overlap();
CREATE TRIGGER ufis_financial_rules_no_overlap
    BEFORE INSERT OR UPDATE ON ufis_financial_rules
    FOR EACH ROW EXECUTE FUNCTION ufis_reject_effective_overlap();
CREATE TRIGGER ufis_accounting_mappings_no_overlap
    BEFORE INSERT OR UPDATE ON ufis_accounting_mappings
    FOR EACH ROW EXECUTE FUNCTION ufis_reject_effective_overlap();

-- ---------------------------------------------------------------------------
-- 3. Derivation decisions: the mandatory evidence for 0/1/N outcomes.
--    An empty sub_idempotency_key represents the zero-impact case or a
--    parent-level MULTIPLE_DERIVATIONS summary.
-- ---------------------------------------------------------------------------
CREATE TABLE derivation_decisions (
    id                       UUID PRIMARY KEY,
    parent_event_id          TEXT NOT NULL REFERENCES inbox_events(event_id) ON DELETE RESTRICT,
    parent_idempotency_key   TEXT NOT NULL,
    sub_idempotency_key      TEXT NOT NULL DEFAULT '',
    outcome                  TEXT NOT NULL CHECK (outcome IN ('NO_FINANCIAL_IMPACT', 'SINGLE_DERIVATION', 'MULTIPLE_DERIVATIONS')),
    derived_count            INT NOT NULL CHECK (derived_count >= 0),
    rule_id                  TEXT NOT NULL,
    rule_version             TEXT NOT NULL,
    reason_code              TEXT NOT NULL,
    knowledge_release_id     UUID NOT NULL REFERENCES ufis_knowledge_releases(id) ON DELETE RESTRICT,
    event_dictionary_version TEXT NOT NULL,
    data_dictionary_version  TEXT NOT NULL,
    contract_schema_version  TEXT NOT NULL,
    decided_at               TIMESTAMPTZ NOT NULL,
    created_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT derivation_decisions_evidence_not_blank CHECK (
        btrim(rule_id) <> ''
        AND btrim(rule_version) <> ''
        AND btrim(reason_code) <> ''
        AND btrim(parent_idempotency_key) <> ''
        AND btrim(event_dictionary_version) <> ''
        AND btrim(data_dictionary_version) <> ''
        AND btrim(contract_schema_version) <> ''
    ),
    CONSTRAINT derivation_decisions_outcome_shape CHECK (
        (outcome = 'NO_FINANCIAL_IMPACT' AND derived_count = 0 AND sub_idempotency_key = '')
        OR (outcome = 'SINGLE_DERIVATION' AND derived_count = 1 AND sub_idempotency_key <> '')
        OR (outcome = 'MULTIPLE_DERIVATIONS' AND derived_count >= 2)
    ),
    CONSTRAINT derivation_decisions_parent_sub_key UNIQUE (parent_event_id, sub_idempotency_key)
);

CREATE INDEX idx_derivation_decisions_release
    ON derivation_decisions (knowledge_release_id);
CREATE INDEX idx_derivation_decisions_outcome
    ON derivation_decisions (parent_event_id, outcome);

-- A parent can only enter NO_FINANCIAL_IMPACT after a matching decision exists.
CREATE FUNCTION enforce_no_financial_impact_evidence()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.status = 'NO_FINANCIAL_IMPACT' THEN
        IF NOT EXISTS (
            SELECT 1
              FROM derivation_decisions d
             WHERE d.parent_event_id = NEW.event_id
               AND d.outcome = 'NO_FINANCIAL_IMPACT'
        ) THEN
            RAISE EXCEPTION 'NO_FINANCIAL_IMPACT requires a derivation_decisions row with rule, version, reason, and knowledge release'
                USING ERRCODE = '23514', CONSTRAINT = 'inbox_events_no_financial_impact_evidence';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER inbox_events_no_financial_impact_evidence
    BEFORE INSERT OR UPDATE OF status ON inbox_events
    FOR EACH ROW EXECUTE FUNCTION enforce_no_financial_impact_evidence();

-- ---------------------------------------------------------------------------
-- 4. Derived financial events: 1..N rows per operational parent.
--    Identity is the semantic sub-key, never derived_seq.
-- ---------------------------------------------------------------------------
CREATE TABLE derived_financial_events (
    derived_event_id          UUID PRIMARY KEY,
    parent_event_id           TEXT NOT NULL REFERENCES inbox_events(event_id) ON DELETE RESTRICT,
    parent_idempotency_key    TEXT NOT NULL,
    sub_idempotency_key       TEXT NOT NULL,
    tenant_id                 TEXT NOT NULL,
    company_id                UUID NOT NULL,
    ledger_id                 TEXT NOT NULL DEFAULT '',
    source_system             TEXT NOT NULL DEFAULT '',
    financial_event_code      TEXT NOT NULL,
    source_line_key           TEXT NOT NULL,
    semantic_target_key       TEXT NOT NULL,
    business_discriminator    TEXT NOT NULL DEFAULT '',
    derived_seq               INT NOT NULL DEFAULT 0 CHECK (derived_seq >= 0),
    rule_id                   TEXT NOT NULL,
    rule_version              TEXT NOT NULL,
    mapping_id                TEXT NOT NULL DEFAULT '',
    mapping_version           TEXT NOT NULL DEFAULT '',
    knowledge_release_id      UUID NOT NULL REFERENCES ufis_knowledge_releases(id) ON DELETE RESTRICT,
    event_dictionary_version  TEXT NOT NULL,
    data_dictionary_version   TEXT NOT NULL,
    contract_schema_version   TEXT NOT NULL,
    derivation_decision_id    UUID NOT NULL REFERENCES derivation_decisions(id) ON DELETE RESTRICT,
    reversal_of_event_id      UUID REFERENCES derived_financial_events(derived_event_id) ON DELETE RESTRICT,
    derived_status            TEXT NOT NULL CHECK (derived_status IN ('PENDING', 'SUBMITTED', 'POSTED', 'DEFERRED', 'FAILED', 'REVERSED')),
    currency                  TEXT NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    amount                    NUMERIC(38, 12) NOT NULL,
    occurred_at               TIMESTAMPTZ NOT NULL,
    effective_at              TIMESTAMPTZ NOT NULL,
    created_at                TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at                TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT derived_financial_events_ids_not_blank CHECK (
        btrim(parent_idempotency_key) <> ''
        AND btrim(sub_idempotency_key) <> ''
        AND btrim(financial_event_code) <> ''
        AND btrim(source_line_key) <> ''
        AND btrim(semantic_target_key) <> ''
        AND btrim(rule_id) <> ''
        AND btrim(rule_version) <> ''
        AND btrim(event_dictionary_version) <> ''
        AND btrim(data_dictionary_version) <> ''
        AND btrim(contract_schema_version) <> ''
    ),
    CONSTRAINT derived_financial_events_self_reversal CHECK (
        reversal_of_event_id IS NULL OR reversal_of_event_id <> derived_event_id
    ),
    CONSTRAINT derived_financial_events_semantic_identity UNIQUE (
        tenant_id, company_id, parent_event_id, sub_idempotency_key
    ),
    -- The linked decision must belong to the same parent and semantic identity.
    CONSTRAINT derived_financial_events_decision_fk
        FOREIGN KEY (parent_event_id, sub_idempotency_key)
        REFERENCES derivation_decisions (parent_event_id, sub_idempotency_key)
        ON DELETE RESTRICT
);

CREATE INDEX idx_derived_events_parent
    ON derived_financial_events (parent_event_id);
CREATE INDEX idx_derived_events_parent_status
    ON derived_financial_events (parent_event_id, derived_status);
CREATE INDEX idx_derived_events_sub_key
    ON derived_financial_events (sub_idempotency_key);
CREATE INDEX idx_derived_events_release
    ON derived_financial_events (knowledge_release_id);
CREATE INDEX idx_derived_events_reversal
    ON derived_financial_events (reversal_of_event_id)
    WHERE reversal_of_event_id IS NOT NULL;

-- ---------------------------------------------------------------------------
-- 5. Extend the inbox lifecycle with the P5 parent states.
--    Mirrors contracts/lifecycle_fsm.go exactly.
-- ---------------------------------------------------------------------------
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
        'RECONCILIATION_REQUIRED',
        'NO_FINANCIAL_IMPACT',
        'PARTIALLY_POSTED'
    ));

COMMENT ON COLUMN inbox_events.status IS
    'Must match contracts.EventStatus: RECEIVED, ACCEPTED, REJECTED, QUEUED, PROCESSING, SUBMITTED, POSTED, RETRY_WAIT, TERMINAL_FAILED, ENGINE_REJECTED, RECONCILIATION_REQUIRED, NO_FINANCIAL_IMPACT, PARTIALLY_POSTED.';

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
        OR (OLD.status = 'PROCESSING' AND NEW.status IN ('SUBMITTED', 'RETRY_WAIT', 'TERMINAL_FAILED', 'NO_FINANCIAL_IMPACT', 'PARTIALLY_POSTED'))
        OR (OLD.status = 'SUBMITTED' AND NEW.status IN ('POSTED', 'RETRY_WAIT', 'TERMINAL_FAILED', 'RECONCILIATION_REQUIRED', 'ENGINE_REJECTED', 'PARTIALLY_POSTED'))
        OR (OLD.status = 'RETRY_WAIT' AND NEW.status IN ('PROCESSING', 'TERMINAL_FAILED'))
        OR (OLD.status = 'RECONCILIATION_REQUIRED' AND NEW.status IN ('POSTED', 'RETRY_WAIT', 'TERMINAL_FAILED', 'ENGINE_REJECTED', 'PARTIALLY_POSTED'))
        OR (OLD.status = 'TERMINAL_FAILED' AND NEW.status IN ('QUEUED', 'POSTED'))
        OR (OLD.status = 'ENGINE_REJECTED' AND NEW.status IN ('QUEUED', 'POSTED'))
        OR (OLD.status = 'PARTIALLY_POSTED' AND NEW.status IN ('POSTED', 'RETRY_WAIT', 'TERMINAL_FAILED', 'RECONCILIATION_REQUIRED'))
    ) THEN
        RAISE EXCEPTION 'illegal inbox event status transition: % -> %', OLD.status, NEW.status
            USING ERRCODE = '23514', CONSTRAINT = 'inbox_events_status_transition_check';
    END IF;
    RETURN NEW;
END;
$$;

COMMENT ON FUNCTION guard_inbox_event_status_transition() IS
    'Mirrors contracts.CanTransition including P5 states; update both maps together when EventStatus changes.';
