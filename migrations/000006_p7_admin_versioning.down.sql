DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM ufis_admin_versions) THEN
        RAISE EXCEPTION 'cannot roll back P7 admin versioning: UFIS admin versions exist';
    END IF;
    IF EXISTS (SELECT 1 FROM ufis_admin_version_events) THEN
        RAISE EXCEPTION 'cannot roll back P7 admin versioning: UFIS admin audit events exist';
    END IF;
END;
$$;

DROP TRIGGER IF EXISTS ufis_admin_versions_guard_transition ON ufis_admin_versions;
DROP TRIGGER IF EXISTS ufis_admin_versions_require_event ON ufis_admin_versions;
DROP TRIGGER IF EXISTS ufis_admin_versions_no_delete ON ufis_admin_versions;
DROP TRIGGER IF EXISTS ufis_admin_versions_initial_draft ON ufis_admin_versions;
DROP TRIGGER IF EXISTS ufis_admin_version_events_no_mutation ON ufis_admin_version_events;
DROP TRIGGER IF EXISTS ufis_financial_rules_admin_immutable ON ufis_financial_rules;
DROP TRIGGER IF EXISTS ufis_accounting_mappings_admin_immutable ON ufis_accounting_mappings;
DROP FUNCTION IF EXISTS ufis_admin_guard_version_transition();
DROP FUNCTION IF EXISTS ufis_admin_require_lifecycle_event();
DROP FUNCTION IF EXISTS ufis_admin_versions_no_delete();
DROP FUNCTION IF EXISTS ufis_admin_guard_initial_version();
DROP FUNCTION IF EXISTS ufis_admin_version_events_append_only();
DROP FUNCTION IF EXISTS ufis_admin_guard_published_definition();
DROP TABLE ufis_admin_version_events;
DROP TABLE ufis_admin_versions;

CREATE OR REPLACE FUNCTION ufis_reject_effective_overlap()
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
