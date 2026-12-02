-- Initial schema for accountant-integration (§9.2, §9.3)
-- Note: Completely independent from accountant_engine PostgreSQL database.

CREATE TABLE IF NOT EXISTS connected_systems (
    id              UUID PRIMARY KEY,
    tenant_id       TEXT NOT NULL,
    company_id      UUID NOT NULL,
    source_system   TEXT NOT NULL,
    system_type     TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'ACTIVE',
    secret_ref      TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, company_id, source_system)
);

CREATE TABLE IF NOT EXISTS connector_configs (
    id                  UUID PRIMARY KEY,
    connected_system_id UUID NOT NULL REFERENCES connected_systems(id) ON DELETE CASCADE,
    connector_type      TEXT NOT NULL,
    adapter_version     TEXT NOT NULL,
    settings            JSONB NOT NULL DEFAULT '{}'::jsonb,
    enabled             BOOLEAN NOT NULL DEFAULT TRUE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS inbox_events (
    event_id        TEXT PRIMARY KEY,
    event_type      TEXT NOT NULL,
    schema_version  TEXT NOT NULL,
    tenant_id       TEXT NOT NULL,
    company_id      UUID NOT NULL,
    ledger_id       TEXT NOT NULL DEFAULT '',
    source_system   TEXT NOT NULL,
    source_event_id TEXT NOT NULL,
    correlation_id  TEXT NOT NULL,
    idempotency_key TEXT NOT NULL,
    occurred_at     TIMESTAMPTZ NOT NULL,
    effective_at    TIMESTAMPTZ NOT NULL,
    received_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    status          TEXT NOT NULL,
    raw_payload     JSONB NOT NULL,
    envelope        JSONB NOT NULL,
    lease_owner     TEXT,
    lease_until     TIMESTAMPTZ,
    next_retry_at   TIMESTAMPTZ,
    attempt_count   INT NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, company_id, source_system, event_type, idempotency_key),
    UNIQUE (source_system, source_event_id)
);

CREATE INDEX IF NOT EXISTS idx_inbox_events_status_retry
    ON inbox_events (status, next_retry_at)
    WHERE status IN ('ACCEPTED', 'QUEUED', 'RETRY_WAIT');

CREATE INDEX IF NOT EXISTS idx_inbox_events_correlation
    ON inbox_events (correlation_id);

CREATE INDEX IF NOT EXISTS idx_inbox_events_company_source
    ON inbox_events (company_id, source_system, received_at DESC);

CREATE TABLE IF NOT EXISTS event_processing_attempts (
    id              UUID PRIMARY KEY,
    event_id        TEXT NOT NULL REFERENCES inbox_events(event_id) ON DELETE CASCADE,
    attempt_no      INT NOT NULL,
    stage           TEXT NOT NULL,
    outcome         TEXT NOT NULL,
    error_class     TEXT,
    error_message   TEXT,
    correlation_id  TEXT NOT NULL,
    started_at      TIMESTAMPTZ NOT NULL,
    finished_at     TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_event_attempts_event_id
    ON event_processing_attempts (event_id, attempt_no);

CREATE TABLE IF NOT EXISTS normalization_records (
    id              UUID PRIMARY KEY,
    event_id        TEXT NOT NULL REFERENCES inbox_events(event_id) ON DELETE CASCADE,
    schema_version  TEXT NOT NULL,
    validation_ok   BOOLEAN NOT NULL,
    canonical_event JSONB,
    errors          JSONB,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS mapping_configs (
    id              UUID PRIMARY KEY,
    tenant_id       TEXT NOT NULL,
    company_id      UUID NOT NULL,
    ledger_id       TEXT NOT NULL DEFAULT '',
    event_type      TEXT NOT NULL,
    version         INT NOT NULL,
    effective_from  TIMESTAMPTZ NOT NULL,
    effective_to    TIMESTAMPTZ,
    mapping_rules   JSONB NOT NULL,
    status          TEXT NOT NULL DEFAULT 'ACTIVE',
    created_by      TEXT NOT NULL,
    approved_by     TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, ledger_id, event_type, version)
);

CREATE TABLE IF NOT EXISTS engine_submissions (
    id              UUID PRIMARY KEY,
    event_id        TEXT NOT NULL REFERENCES inbox_events(event_id) ON DELETE CASCADE,
    idempotency_key TEXT NOT NULL,
    engine_entry_id UUID,
    entry_number    TEXT,
    status          TEXT NOT NULL,
    failure_class   TEXT,
    response_summary JSONB,
    submitted_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_engine_submissions_event_id
    ON engine_submissions (event_id);

CREATE TABLE IF NOT EXISTS dead_letter_events (
    id              UUID PRIMARY KEY,
    event_id        TEXT NOT NULL REFERENCES inbox_events(event_id) ON DELETE CASCADE,
    reason          TEXT NOT NULL,
    attempt_count   INT NOT NULL,
    replayed_at     TIMESTAMPTZ,
    replayed_by     TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS outbox_messages (
    id              UUID PRIMARY KEY,
    event_id        TEXT NOT NULL,
    destination     TEXT NOT NULL,
    payload         JSONB NOT NULL,
    status          TEXT NOT NULL DEFAULT 'PENDING',
    attempt_count   INT NOT NULL DEFAULT 0,
    next_retry_at   TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    delivered_at    TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS reconciliation_runs (
    id              UUID PRIMARY KEY,
    company_id      UUID NOT NULL,
    source_system   TEXT NOT NULL,
    ledger_id       TEXT NOT NULL DEFAULT '',
    period_start    TIMESTAMPTZ NOT NULL,
    period_end      TIMESTAMPTZ NOT NULL,
    status          TEXT NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at    TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS reconciliation_items (
    id              UUID PRIMARY KEY,
    run_id          UUID NOT NULL REFERENCES reconciliation_runs(id) ON DELETE CASCADE,
    event_id        TEXT,
    source_ref      TEXT,
    discrepancy_type TEXT NOT NULL,
    expected_amount NUMERIC(20, 6),
    actual_amount   NUMERIC(20, 6),
    currency        TEXT,
    status          TEXT NOT NULL DEFAULT 'OPEN',
    resolution_note TEXT,
    resolved_by     TEXT,
    resolved_at     TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS audit_records (
    id              UUID PRIMARY KEY,
    actor_id        TEXT NOT NULL,
    tenant_id       TEXT NOT NULL,
    company_id      UUID,
    action          TEXT NOT NULL,
    target_type     TEXT NOT NULL,
    target_id       TEXT NOT NULL,
    reason          TEXT,
    details         JSONB,
    occurred_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_audit_records_tenant_time
    ON audit_records (tenant_id, occurred_at DESC);
