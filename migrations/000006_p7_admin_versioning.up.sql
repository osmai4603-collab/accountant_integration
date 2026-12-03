-- P7-01: immutable administrative lifecycle for the P5 UFIS rules/mappings.

CREATE TABLE ufis_admin_versions (
    dictionary_type TEXT NOT NULL CHECK (dictionary_type IN ('RULE', 'MAPPING')),
    version_id UUID NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('DRAFT', 'PUBLISHED', 'SUSPENDED', 'RETIRED', 'SUPERSEDED')),
    created_by TEXT NOT NULL,
    created_role TEXT NOT NULL,
    approved_by TEXT,
    approved_role TEXT,
    reason TEXT NOT NULL,
    supersedes_id UUID,
    retired_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (dictionary_type, version_id),
    CONSTRAINT ufis_admin_versions_reason_not_blank CHECK (btrim(reason) <> ''),
    CONSTRAINT ufis_admin_versions_creator_not_blank CHECK (btrim(created_by) <> '' AND btrim(created_role) <> ''),
    CONSTRAINT ufis_admin_versions_approval_shape CHECK (
        (status IN ('DRAFT', 'PUBLISHED', 'SUSPENDED') AND retired_at IS NULL)
        OR (status IN ('RETIRED', 'SUPERSEDED') AND retired_at IS NOT NULL)
    ),
    CONSTRAINT ufis_admin_versions_approval_sod CHECK (
        approved_by IS NULL OR approved_by <> created_by
    ),
    CONSTRAINT ufis_admin_versions_not_self_superseding CHECK (
        supersedes_id IS NULL OR supersedes_id <> version_id
    ),
    CONSTRAINT ufis_admin_versions_supersedes_fk FOREIGN KEY (dictionary_type, supersedes_id)
        REFERENCES ufis_admin_versions(dictionary_type, version_id) ON DELETE RESTRICT
);
CREATE INDEX idx_ufis_admin_versions_status
    ON ufis_admin_versions (dictionary_type, status, created_at DESC);
CREATE INDEX idx_ufis_admin_versions_supersedes
    ON ufis_admin_versions (dictionary_type, supersedes_id)
    WHERE supersedes_id IS NOT NULL;

CREATE TABLE ufis_admin_version_events (
    id UUID PRIMARY KEY,
    dictionary_type TEXT NOT NULL CHECK (dictionary_type IN ('RULE', 'MAPPING')),
    version_id UUID NOT NULL,
    action TEXT NOT NULL CHECK (action IN ('CREATED', 'PUBLISHED', 'SUSPENDED', 'RESUMED', 'RETIRED', 'SUPERSEDED')),
    actor_id TEXT NOT NULL,
    actor_role TEXT NOT NULL,
    reason TEXT NOT NULL,
    before_state JSONB,
    after_state JSONB NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ufis_admin_version_events_reason_not_blank CHECK (btrim(reason) <> ''),
    CONSTRAINT ufis_admin_version_events_actor_not_blank CHECK (btrim(actor_id) <> '' AND btrim(actor_role) <> ''),
    CONSTRAINT ufis_admin_version_events_target_fk
        FOREIGN KEY (dictionary_type, version_id)
        REFERENCES ufis_admin_versions(dictionary_type, version_id) ON DELETE RESTRICT
);
CREATE INDEX idx_ufis_admin_version_events_target
    ON ufis_admin_version_events (dictionary_type, version_id, occurred_at);

CREATE FUNCTION ufis_admin_guard_initial_version()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.status <> 'DRAFT' OR NEW.approved_by IS NOT NULL OR NEW.approved_role IS NOT NULL OR NEW.retired_at IS NOT NULL THEN
        RAISE EXCEPTION 'UFIS admin versions must be created as unapproved drafts'
            USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER ufis_admin_versions_initial_draft
    BEFORE INSERT ON ufis_admin_versions
    FOR EACH ROW EXECUTE FUNCTION ufis_admin_guard_initial_version();

CREATE FUNCTION ufis_admin_versions_no_delete()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'ufis_admin_versions rows cannot be deleted'
        USING ERRCODE = '55000';
END;
$$;
CREATE TRIGGER ufis_admin_versions_no_delete
    BEFORE DELETE ON ufis_admin_versions
    FOR EACH ROW EXECUTE FUNCTION ufis_admin_versions_no_delete();

CREATE FUNCTION ufis_admin_guard_published_definition()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    kind TEXT := CASE TG_TABLE_NAME
        WHEN 'ufis_financial_rules' THEN 'RULE'
        ELSE 'MAPPING'
    END;
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF EXISTS (
            SELECT 1 FROM ufis_admin_versions
            WHERE dictionary_type = kind AND version_id = OLD.id
        ) THEN
            RAISE EXCEPTION 'admin-managed UFIS % version % cannot be deleted', kind, OLD.id
                USING ERRCODE = '55000';
        END IF;
        RETURN OLD;
    END IF;

    IF EXISTS (
        SELECT 1 FROM ufis_admin_versions
        WHERE dictionary_type = kind AND version_id = OLD.id AND status <> 'DRAFT'
    ) THEN
        RAISE EXCEPTION 'published UFIS % version % is immutable', kind, OLD.id
            USING ERRCODE = '55000';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER ufis_financial_rules_admin_immutable
    BEFORE UPDATE OR DELETE ON ufis_financial_rules
    FOR EACH ROW EXECUTE FUNCTION ufis_admin_guard_published_definition();
CREATE TRIGGER ufis_accounting_mappings_admin_immutable
    BEFORE UPDATE OR DELETE ON ufis_accounting_mappings
    FOR EACH ROW EXECUTE FUNCTION ufis_admin_guard_published_definition();

CREATE FUNCTION ufis_admin_version_events_append_only()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'ufis_admin_version_events is append-only; % is prohibited', TG_OP
        USING ERRCODE = '55000';
END;
$$;
CREATE TRIGGER ufis_admin_version_events_no_mutation
    BEFORE UPDATE OR DELETE ON ufis_admin_version_events
    FOR EACH ROW EXECUTE FUNCTION ufis_admin_version_events_append_only();

-- Lifecycle metadata is mutable only through the supported state machine.
CREATE FUNCTION ufis_admin_guard_version_transition()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    IF (to_jsonb(OLD) - ARRAY['status','approved_by','approved_role','retired_at','updated_at'])
       IS DISTINCT FROM (to_jsonb(NEW) - ARRAY['status','approved_by','approved_role','retired_at','updated_at']) THEN
        RAISE EXCEPTION 'UFIS admin version identity and definition metadata are immutable'
            USING ERRCODE = '55000';
    END IF;
    IF NOT (
        (OLD.status = 'DRAFT' AND NEW.status = 'PUBLISHED'
            AND NEW.approved_by IS NOT NULL AND NEW.retired_at IS NULL
            AND OLD.approved_by IS NULL AND OLD.approved_role IS NULL)
        OR (OLD.status = 'PUBLISHED' AND NEW.status IN ('RETIRED','SUPERSEDED')
            AND NEW.retired_at IS NOT NULL
            AND NEW.approved_by IS NOT DISTINCT FROM OLD.approved_by
            AND NEW.approved_role IS NOT DISTINCT FROM OLD.approved_role)
        OR (OLD.status = 'PUBLISHED' AND NEW.status = 'SUSPENDED'
            AND NEW.retired_at IS NULL
            AND NEW.approved_by IS NOT DISTINCT FROM OLD.approved_by
            AND NEW.approved_role IS NOT DISTINCT FROM OLD.approved_role)
        OR (OLD.status = 'SUSPENDED' AND NEW.status = 'PUBLISHED'
            AND NEW.retired_at IS NULL
            AND NEW.approved_by IS NOT DISTINCT FROM OLD.approved_by
            AND NEW.approved_role IS NOT DISTINCT FROM OLD.approved_role)
        OR (OLD.status = 'SUSPENDED' AND NEW.status IN ('RETIRED','SUPERSEDED')
            AND NEW.retired_at IS NOT NULL
            AND NEW.approved_by IS NOT DISTINCT FROM OLD.approved_by
            AND NEW.approved_role IS NOT DISTINCT FROM OLD.approved_role)
    ) THEN
        RAISE EXCEPTION 'illegal UFIS admin lifecycle transition: % -> %', OLD.status, NEW.status
            USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER ufis_admin_versions_guard_transition
    BEFORE UPDATE ON ufis_admin_versions
    FOR EACH ROW EXECUTE FUNCTION ufis_admin_guard_version_transition();

CREATE FUNCTION ufis_admin_require_lifecycle_event()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    expected_action TEXT;
BEGIN
    expected_action := CASE
        WHEN NEW.status = 'PUBLISHED' AND OLD.status = 'SUSPENDED' THEN 'RESUMED'
        WHEN NEW.status = 'PUBLISHED' THEN 'PUBLISHED'
        WHEN NEW.status = 'SUSPENDED' THEN 'SUSPENDED'
        WHEN NEW.status = 'RETIRED' THEN 'RETIRED'
        WHEN NEW.status = 'SUPERSEDED' THEN 'SUPERSEDED'
        ELSE NULL
    END;
    IF expected_action IS NOT NULL AND NOT EXISTS (
        SELECT 1 FROM ufis_admin_version_events e
        WHERE e.dictionary_type=NEW.dictionary_type AND e.version_id=NEW.version_id
          AND e.action=expected_action
          AND (expected_action <> 'PUBLISHED' OR e.actor_id=NEW.approved_by)
    ) THEN
        RAISE EXCEPTION 'UFIS lifecycle transition requires an append-only event'
            USING ERRCODE = '23514';
    END IF;
    RETURN NULL;
END;
$$;
CREATE CONSTRAINT TRIGGER ufis_admin_versions_require_event
    AFTER UPDATE ON ufis_admin_versions
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION ufis_admin_require_lifecycle_event();

-- Retiring or superseding an immutable definition changes only its lifecycle
-- registry record; selectors and overlap checks must honor that status.
CREATE OR REPLACE FUNCTION ufis_reject_effective_overlap()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    conflict_id UUID;
    scope_key   TEXT;
    retired_filter TEXT := '';
    dictionary_kind TEXT;
BEGIN
    IF NEW.effective_to IS NOT NULL AND NEW.effective_to <= NEW.effective_from THEN
        RAISE EXCEPTION '%: effective_to must be after effective_from', TG_TABLE_NAME
            USING ERRCODE = '23514', CONSTRAINT = TG_TABLE_NAME || '_effective_window_check';
    END IF;

    IF TG_TABLE_NAME = 'ufis_financial_rules' THEN
        dictionary_kind := 'RULE';
    ELSIF TG_TABLE_NAME = 'ufis_accounting_mappings' THEN
        dictionary_kind := 'MAPPING';
    END IF;

    IF dictionary_kind IS NOT NULL THEN
        retired_filter := format(
            'AND NOT EXISTS (
                SELECT 1 FROM ufis_admin_versions v
                WHERE v.dictionary_type = %L AND v.version_id = t.id
                  AND v.status IN (''SUSPENDED'', ''RETIRED'', ''SUPERSEDED'')
            )',
            dictionary_kind
        );
    END IF;

    IF NEW.is_active THEN
        scope_key := TG_TABLE_NAME || ':' || NEW.scope_type || ':'
            || COALESCE(NEW.tenant_id, '') || ':' || COALESCE(NEW.company_id::text, '');
        PERFORM pg_advisory_xact_lock(hashtext('ufis_effective_window'), hashtext(scope_key));

        EXECUTE format(
            'SELECT t.id FROM %I t
              WHERE t.id <> $1
                AND t.is_active
                %s
                AND t.scope_type = $2
                AND t.tenant_id IS NOT DISTINCT FROM $3
                AND t.company_id IS NOT DISTINCT FROM $4
                AND tstzrange(t.effective_from, COALESCE(t.effective_to, ''infinity''::timestamptz), ''[)'')
                 && tstzrange($5, COALESCE($6, ''infinity''::timestamptz), ''[)'')
              LIMIT 1',
            TG_TABLE_NAME,
            retired_filter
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
