package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/admin"
)

type UFISAdminStore struct{ pool *pgxpool.Pool }

func CheckUFISAdminSchema(ctx context.Context, pool *pgxpool.Pool) error {
	if pool == nil {
		return errors.New("postgres UFIS admin: pool is required")
	}
	var ready bool
	err := pool.QueryRow(ctx, `SELECT
		to_regclass(current_schema() || '.ufis_admin_versions') IS NOT NULL
		AND to_regclass(current_schema() || '.ufis_admin_version_events') IS NOT NULL
		AND EXISTS (SELECT 1 FROM pg_trigger WHERE tgname='ufis_financial_rules_admin_immutable'
			AND tgrelid=to_regclass(current_schema() || '.ufis_financial_rules') AND NOT tgisinternal)
		AND EXISTS (SELECT 1 FROM pg_trigger WHERE tgname='ufis_accounting_mappings_admin_immutable'
			AND tgrelid=to_regclass(current_schema() || '.ufis_accounting_mappings') AND NOT tgisinternal)
		AND EXISTS (SELECT 1 FROM pg_trigger WHERE tgname='ufis_admin_version_events_no_mutation'
			AND tgrelid=to_regclass(current_schema() || '.ufis_admin_version_events') AND NOT tgisinternal)`).Scan(&ready)
	if err != nil {
		return fmt.Errorf("postgres UFIS admin: check schema: %w", err)
	}
	if !ready {
		return errors.New("postgres UFIS admin: P7 versioning schema is unavailable")
	}
	return nil
}

func NewUFISAdminStore(pool *pgxpool.Pool) (*UFISAdminStore, error) {
	if pool == nil {
		return nil, errors.New("postgres UFIS admin: pool is required")
	}
	return &UFISAdminStore{pool: pool}, nil
}

func (s *UFISAdminStore) CreateDraft(ctx context.Context, kind admin.UFISKind, definition json.RawMessage,
	actor, role, reason string, supersedes *uuid.UUID) (admin.UFISVersion, error) {
	if s == nil || s.pool == nil || !admin.ValidateUFISKind(kind) ||
		strings.TrimSpace(actor) == "" || strings.TrimSpace(role) == "" || strings.TrimSpace(reason) == "" ||
		admin.ValidateUFISDefinition(kind, definition) != nil {
		return admin.UFISVersion{}, admin.ErrInvalidUFISDefinition
	}
	id := uuid.New()
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return admin.UFISVersion{}, fmt.Errorf("postgres UFIS admin: begin draft: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if supersedes != nil {
		if err := s.ensureSupersededScope(ctx, tx, kind, *supersedes, definition); err != nil {
			return admin.UFISVersion{}, err
		}
	}
	if err := insertUFISDefinition(ctx, tx, kind, id, definition, actor); err != nil {
		return admin.UFISVersion{}, definitionError(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO ufis_admin_versions
		(dictionary_type,version_id,status,created_by,created_role,reason,supersedes_id)
		VALUES ($1,$2,'DRAFT',$3,$4,$5,$6)`, string(kind), id, actor, role, strings.TrimSpace(reason), supersedes); err != nil {
		return admin.UFISVersion{}, definitionError(err)
	}
	version, err := loadUFISVersion(ctx, tx, kind, id, "", nil)
	if err != nil {
		return admin.UFISVersion{}, err
	}
	if err := appendUFISVersionEvent(ctx, tx, version, "CREATED", actor, role, reason, nil); err != nil {
		return admin.UFISVersion{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return admin.UFISVersion{}, fmt.Errorf("postgres UFIS admin: commit draft: %w", err)
	}
	return version, nil
}

func (s *UFISAdminStore) ListVersions(ctx context.Context, tenantID string, companyIDs []uuid.UUID, kind admin.UFISKind) ([]admin.UFISVersion, error) {
	if s == nil || s.pool == nil || strings.TrimSpace(tenantID) == "" {
		return nil, errors.New("postgres UFIS admin: tenant scope is required")
	}
	kinds := []admin.UFISKind{admin.UFISRule, admin.UFISMapping}
	if admin.ValidateUFISKind(kind) {
		kinds = []admin.UFISKind{kind}
	}
	result := make([]admin.UFISVersion, 0)
	for _, current := range kinds {
		rows, err := s.pool.Query(ctx, versionQuery(current)+`
			AND (d.scope_type='GLOBAL'
			    OR (d.scope_type='TENANT' AND d.tenant_id=$1)
			    OR (d.scope_type='COMPANY' AND d.tenant_id=$1 AND d.company_id=ANY($2::uuid[])))
			    ORDER BY v.created_at DESC, v.version_id`, tenantID, uuidArrayLiteral(companyIDs))
		if err != nil {
			return nil, fmt.Errorf("postgres UFIS admin: list %s versions: %w", current, err)
		}
		for rows.Next() {
			version, err := scanUFISVersion(rows, current)
			if err != nil {
				rows.Close()
				return nil, err
			}
			result = append(result, version)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, fmt.Errorf("postgres UFIS admin: read versions: %w", err)
		}
		rows.Close()
	}
	return result, nil
}

func (s *UFISAdminStore) GetVersion(ctx context.Context, tenantID string, companyIDs []uuid.UUID, kind admin.UFISKind, id uuid.UUID) (admin.UFISVersion, error) {
	if s == nil || s.pool == nil || strings.TrimSpace(tenantID) == "" || id == uuid.Nil || !admin.ValidateUFISKind(kind) {
		return admin.UFISVersion{}, admin.ErrUFISVersionNotFound
	}
	row := s.pool.QueryRow(ctx, versionQuery(kind)+`
		AND v.version_id=$3 AND (d.scope_type='GLOBAL'
		    OR (d.scope_type='TENANT' AND d.tenant_id=$1)
		    OR (d.scope_type='COMPANY' AND d.tenant_id=$1 AND d.company_id=ANY($2::uuid[])))`,
		tenantID, uuidArrayLiteral(companyIDs), id)
	version, err := scanUFISVersion(row, kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return admin.UFISVersion{}, admin.ErrUFISVersionNotFound
	}
	return version, err
}

func (s *UFISAdminStore) Transition(ctx context.Context, tenantID string, companyIDs []uuid.UUID, kind admin.UFISKind,
	id uuid.UUID, action, actor, role, reason string) (admin.UFISVersion, error) {
	if s == nil || s.pool == nil || !admin.ValidateUFISKind(kind) || id == uuid.Nil ||
		strings.TrimSpace(actor) == "" || strings.TrimSpace(role) == "" || strings.TrimSpace(reason) == "" {
		return admin.UFISVersion{}, admin.ErrUFISStateConflict
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return admin.UFISVersion{}, fmt.Errorf("postgres UFIS admin: begin transition: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	before, err := loadUFISVersion(ctx, tx, kind, id, tenantID, companyIDs)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return admin.UFISVersion{}, admin.ErrUFISVersionNotFound
		}
		return admin.UFISVersion{}, err
	}
	var createdBy string
	if err := tx.QueryRow(ctx, `SELECT created_by FROM ufis_admin_versions
		WHERE dictionary_type=$1 AND version_id=$2 FOR UPDATE`, string(kind), id).Scan(&createdBy); err != nil {
		return admin.UFISVersion{}, fmt.Errorf("postgres UFIS admin: lock version: %w", err)
	}
	if action == "PUBLISH" && actor == createdBy {
		return admin.UFISVersion{}, admin.ErrUFISStateConflict
	}
	now := time.Now().UTC()
	var eventAction string
	switch action {
	case "PUBLISH":
		if before.Status != "DRAFT" {
			return admin.UFISVersion{}, admin.ErrUFISStateConflict
		}
		if before.Supersedes != nil {
			parent, err := loadUFISVersion(ctx, tx, kind, *before.Supersedes, tenantID, companyIDs)
			if err != nil || (parent.Status != "PUBLISHED" && parent.Status != "SUSPENDED" && parent.Status != "RETIRED") {
				return admin.UFISVersion{}, admin.ErrUFISStateConflict
			}
			if parent.Status == "PUBLISHED" || parent.Status == "SUSPENDED" {
				parentStatus := parent.Status
				if _, err := tx.Exec(ctx, `UPDATE ufis_admin_versions SET status='SUPERSEDED',retired_at=$3,updated_at=$3
					WHERE dictionary_type=$1 AND version_id=$2`, string(kind), *before.Supersedes, now); err != nil {
					return admin.UFISVersion{}, fmt.Errorf("postgres UFIS admin: supersede previous version: %w", err)
				}
				parent.Status = "SUPERSEDED"
				if err := appendUFISVersionEvent(ctx, tx, parent, "SUPERSEDED", actor, role, reason, map[string]string{"status": parentStatus}); err != nil {
					return admin.UFISVersion{}, err
				}
			}
		}
		if err := setUFISActive(ctx, tx, kind, id, true); err != nil {
			return admin.UFISVersion{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE ufis_admin_versions
			SET status='PUBLISHED',approved_by=$3,approved_role=$4,updated_at=$5
			WHERE dictionary_type=$1 AND version_id=$2`, string(kind), id, actor, role, now); err != nil {
			return admin.UFISVersion{}, lifecycleError("publish", err)
		}
		eventAction = "PUBLISHED"
	case "RETIRE":
		if before.Status != "PUBLISHED" && before.Status != "SUSPENDED" {
			return admin.UFISVersion{}, admin.ErrUFISStateConflict
		}
		if _, err := tx.Exec(ctx, `UPDATE ufis_admin_versions SET status='RETIRED',retired_at=$3,updated_at=$3
			WHERE dictionary_type=$1 AND version_id=$2`, string(kind), id, now); err != nil {
			return admin.UFISVersion{}, lifecycleError("retire", err)
		}
		eventAction = "RETIRED"
	case "SUSPEND":
		if before.Status != "PUBLISHED" {
			return admin.UFISVersion{}, admin.ErrUFISStateConflict
		}
		if actor == before.CreatedBy {
			return admin.UFISVersion{}, admin.ErrUFISStateConflict
		}
		if _, err := tx.Exec(ctx, `UPDATE ufis_admin_versions SET status='SUSPENDED',updated_at=$3
			WHERE dictionary_type=$1 AND version_id=$2`, string(kind), id, now); err != nil {
			return admin.UFISVersion{}, lifecycleError("suspend", err)
		}
		eventAction = "SUSPENDED"
	case "RESUME":
		if before.Status != "SUSPENDED" || actor == before.CreatedBy {
			return admin.UFISVersion{}, admin.ErrUFISStateConflict
		}
		if _, err := tx.Exec(ctx, `UPDATE ufis_admin_versions SET status='PUBLISHED',updated_at=$3
			WHERE dictionary_type=$1 AND version_id=$2`, string(kind), id, now); err != nil {
			return admin.UFISVersion{}, lifecycleError("resume", err)
		}
		eventAction = "RESUMED"
	default:
		return admin.UFISVersion{}, admin.ErrUFISStateConflict
	}
	after, err := loadUFISVersion(ctx, tx, kind, id, "", nil)
	if err != nil {
		return admin.UFISVersion{}, err
	}
	if err := appendUFISVersionEvent(ctx, tx, after, eventAction, actor, role, reason, map[string]string{"status": before.Status}); err != nil {
		return admin.UFISVersion{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return admin.UFISVersion{}, lifecycleError("commit", err)
	}
	return after, nil
}

func versionQuery(kind admin.UFISKind) string {
	table := tableForUFISKind(kind)
	return `SELECT v.version_id,v.status,v.created_by,v.created_role,COALESCE(v.approved_by,''),COALESCE(v.approved_role,''),
		v.reason,v.supersedes_id,v.retired_at,v.created_at,to_jsonb(d)
		FROM ufis_admin_versions v JOIN ` + table + ` d ON d.id=v.version_id
		WHERE v.dictionary_type='` + string(kind) + `'`
}

type ufisScanner interface{ Scan(...any) error }

func scanUFISVersion(row ufisScanner, kind admin.UFISKind) (admin.UFISVersion, error) {
	var version admin.UFISVersion
	var definition []byte
	version.Kind = kind
	err := row.Scan(&version.ID, &version.Status, &version.CreatedBy, &version.CreatedRole,
		&version.ApprovedBy, &version.ApprovedRole, &version.Reason, &version.Supersedes,
		&version.RetiredAt, &version.CreatedAt, &definition)
	if err != nil {
		return admin.UFISVersion{}, err
	}
	version.Definition = definition
	return version, nil
}

func loadUFISVersion(ctx context.Context, tx pgx.Tx, kind admin.UFISKind, id uuid.UUID, tenantID string, companyIDs []uuid.UUID) (admin.UFISVersion, error) {
	query := versionQuery(kind) + ` AND v.version_id=$1`
	args := []any{id}
	if tenantID != "" {
		query += ` AND (d.scope_type='GLOBAL'
			OR (d.scope_type='TENANT' AND d.tenant_id=$2)
			OR (d.scope_type='COMPANY' AND d.tenant_id=$2 AND d.company_id=ANY($3::uuid[])))`
		args = append(args, tenantID, uuidArrayLiteral(companyIDs))
	}
	return scanUFISVersion(tx.QueryRow(ctx, query, args...), kind)
}

func tableForUFISKind(kind admin.UFISKind) string {
	if kind == admin.UFISRule {
		return "ufis_financial_rules"
	}
	return "ufis_accounting_mappings"
}

func insertUFISDefinition(ctx context.Context, tx pgx.Tx, kind admin.UFISKind, id uuid.UUID, raw json.RawMessage, actor string) error {
	if kind == admin.UFISRule {
		var d admin.FinancialRuleDefinition
		if err := json.Unmarshal(raw, &d); err != nil {
			return admin.ErrInvalidUFISDefinition
		}
		_, err := tx.Exec(ctx, `INSERT INTO ufis_financial_rules
			(id,rule_id,version,name_ar,description,event_code,eligibility_predicate,recognition_basis,
			 measurement_basis,reason_code,outcome,reversal_policy,scope_type,tenant_id,company_id,
			 knowledge_release_id,effective_from,effective_to,is_active,created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,FALSE,$19)`,
			id, d.RuleID, d.Version, d.NameAr, d.Description, d.EventCode, string(d.EligibilityPredicate), d.RecognitionBasis,
			d.MeasurementBasis, d.ReasonCode, d.Outcome, d.ReversalPolicy, d.Scope.Type, nullIfEmpty(d.Scope.TenantID),
			d.Scope.CompanyID, d.KnowledgeReleaseID, d.EffectiveFrom, d.EffectiveTo, actor)
		if err != nil {
			return fmt.Errorf("postgres UFIS admin: insert rule draft: %w", err)
		}
		return nil
	}
	var d admin.AccountingMappingDefinition
	if err := json.Unmarshal(raw, &d); err != nil {
		return admin.ErrInvalidUFISDefinition
	}
	_, err := tx.Exec(ctx, `INSERT INTO ufis_accounting_mappings
		(id,mapping_id,version,financial_event_code,name_ar,description,journal_template,functional_currency,
		 exchange_rate_source,scope_type,tenant_id,company_id,knowledge_release_id,effective_from,effective_to,
		 is_active,created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8,$9,$10,$11,$12,$13,$14,$15,FALSE,$16)`,
		id, d.MappingID, d.Version, d.FinancialEventCode, d.NameAr, d.Description, string(d.JournalTemplate),
		d.FunctionalCurrency, nullIfEmpty(d.ExchangeRateSource), d.Scope.Type, nullIfEmpty(d.Scope.TenantID),
		d.Scope.CompanyID, d.KnowledgeReleaseID, d.EffectiveFrom, d.EffectiveTo, actor)
	if err != nil {
		return fmt.Errorf("postgres UFIS admin: insert mapping draft: %w", err)
	}
	return nil
}

func nullIfEmpty(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

func uuidArrayLiteral(ids []uuid.UUID) string {
	values := make([]string, len(ids))
	for i := range ids {
		values[i] = ids[i].String()
	}
	return "{" + strings.Join(values, ",") + "}"
}

func setUFISActive(ctx context.Context, tx pgx.Tx, kind admin.UFISKind, id uuid.UUID, active bool) error {
	_, err := tx.Exec(ctx, `UPDATE `+tableForUFISKind(kind)+` SET is_active=$2 WHERE id=$1`, id, active)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && (pgErr.Code == "23P01" || pgErr.Code == "23514" || pgErr.Code == "55000") {
			return admin.ErrUFISStateConflict
		}
		return fmt.Errorf("postgres UFIS admin: update lifecycle status: %w", err)
	}
	return nil
}

func appendUFISVersionEvent(ctx context.Context, tx pgx.Tx, version admin.UFISVersion, action, actor, role, reason string, before map[string]string) error {
	var beforeJSON any
	if before != nil {
		encoded, err := json.Marshal(before)
		if err != nil {
			return err
		}
		beforeJSON = string(encoded)
	}
	after, err := json.Marshal(map[string]string{"status": version.Status, "version_id": version.ID.String()})
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO ufis_admin_version_events
		(id,dictionary_type,version_id,action,actor_id,actor_role,reason,before_state,after_state)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9::jsonb)`,
		uuid.New(), string(version.Kind), version.ID, action, actor, role, strings.TrimSpace(reason), beforeJSON, string(after))
	if err != nil {
		return fmt.Errorf("postgres UFIS admin: append lifecycle audit event: %w", err)
	}
	return nil
}

func (s *UFISAdminStore) ensureSupersededScope(ctx context.Context, tx pgx.Tx, kind admin.UFISKind, previousID uuid.UUID, raw json.RawMessage) error {
	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM ufis_admin_versions
		WHERE dictionary_type=$1 AND version_id=$2 FOR SHARE`, string(kind), previousID).Scan(&status); err != nil ||
		(status != "PUBLISHED" && status != "SUSPENDED" && status != "RETIRED") {
		if status != "RETIRED" {
			return admin.ErrUFISStateConflict
		}
	}
	var oldScopeType string
	var oldTenant *string
	var oldCompany *uuid.UUID
	err := tx.QueryRow(ctx, `SELECT scope_type,tenant_id,company_id FROM `+tableForUFISKind(kind)+` WHERE id=$1`, previousID).
		Scan(&oldScopeType, &oldTenant, &oldCompany)
	if err != nil {
		return admin.ErrUFISVersionNotFound
	}
	var newScopeType string
	var newTenant *string
	var newCompany *uuid.UUID
	if kind == admin.UFISRule {
		var definition admin.FinancialRuleDefinition
		if json.Unmarshal(raw, &definition) != nil {
			return admin.ErrInvalidUFISDefinition
		}
		newScopeType, newTenant, newCompany = definition.Scope.Type, stringPointerOrNil(definition.Scope.TenantID), definition.Scope.CompanyID
	} else {
		var definition admin.AccountingMappingDefinition
		if json.Unmarshal(raw, &definition) != nil {
			return admin.ErrInvalidUFISDefinition
		}
		newScopeType, newTenant, newCompany = definition.Scope.Type, stringPointerOrNil(definition.Scope.TenantID), definition.Scope.CompanyID
	}
	if oldScopeType != newScopeType || !sameStringPointer(oldTenant, newTenant) || !sameUUID(oldCompany, newCompany) {
		return admin.ErrInvalidUFISDefinition
	}
	return nil
}

func sameUUID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func stringPointerOrNil(value string) *string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return &value
}

func sameStringPointer(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func lifecycleError(operation string, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && (pgErr.Code == "23P01" || pgErr.Code == "23514" || pgErr.Code == "23505" || pgErr.Code == "55000") {
		return admin.ErrUFISStateConflict
	}
	return fmt.Errorf("postgres UFIS admin: %s: %w", operation, err)
}

func definitionError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return admin.ErrUFISStateConflict
		case "23502", "23503", "23514":
			return admin.ErrInvalidUFISDefinition
		}
	}
	return fmt.Errorf("postgres UFIS admin: persist definition: %w", err)
}
