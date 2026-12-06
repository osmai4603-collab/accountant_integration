package orchestration

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/identity"
	"github.com/osmai4603-collab/accountant_integration/internal/mapping"
)

type IdentityMappingStore struct{ pool *pgxpool.Pool }

func NewIdentityMappingStore(pool *pgxpool.Pool) (*IdentityMappingStore, error) {
	if pool == nil {
		return nil, errors.New("postgres mapping: pool is required")
	}
	return &IdentityMappingStore{pool: pool}, nil
}

func (s *IdentityMappingStore) ActiveBinding(ctx context.Context, sourceSystem, tenantID string, companyID uuid.UUID) (identity.TenantContext, error) {
	if s == nil || s.pool == nil {
		return identity.TenantContext{}, errors.New("postgres mapping: store is not configured")
	}
	var binding identity.TenantContext
	err := s.pool.QueryRow(ctx, `
		SELECT tenant_id, company_id, source_system, allowed_ledger_ids
		FROM connected_systems
		WHERE source_system=$1 AND tenant_id=$2 AND company_id=$3 AND status='ACTIVE'`,
		sourceSystem, tenantID, companyID).Scan(
		&binding.TenantID, &binding.CompanyID, &binding.SourceSystem, &binding.AllowedLedgerIDs,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.TenantContext{}, identity.ErrUnauthorizedSourceBinding
	}
	if err != nil {
		return identity.TenantContext{}, fmt.Errorf("postgres mapping: resolve active source binding: %w", err)
	}
	return binding, nil
}

func (s *IdentityMappingStore) EffectiveMapping(ctx context.Context, tenant identity.TenantContext, eventType string, effectiveAt time.Time) (mapping.Mapping, error) {
	if s == nil || s.pool == nil {
		return mapping.Mapping{}, errors.New("postgres mapping: store is not configured")
	}
	if tenant.CompanyID == uuid.Nil || tenant.TenantID == "" || tenant.LedgerID == "" || eventType == "" || effectiveAt.IsZero() {
		return mapping.Mapping{}, mapping.ErrMappingNotFound
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, version, effective_from, effective_to, mapping_rules
		FROM mapping_configs
		WHERE tenant_id=$1 AND company_id=$2 AND ledger_id=$3 AND event_type=$4
		  AND status='ACTIVE' AND effective_from <= $5
	  	  AND (effective_to IS NULL OR $5 < effective_to)
		ORDER BY version DESC
		LIMIT 2`, tenant.TenantID, tenant.CompanyID, tenant.LedgerID, eventType, effectiveAt)
	if err != nil {
		return mapping.Mapping{}, fmt.Errorf("postgres mapping: select effective mapping: %w", err)
	}
	defer rows.Close()
	var selected mapping.Mapping
	count := 0
	for rows.Next() {
		var candidate mapping.Mapping
		var effectiveTo sql.NullTime
		if err := rows.Scan(&candidate.ID, &candidate.Version, &candidate.EffectiveFrom, &effectiveTo, &candidate.Rules); err != nil {
			return mapping.Mapping{}, fmt.Errorf("postgres mapping: read effective mapping: %w", err)
		}
		if effectiveTo.Valid {
			candidate.EffectiveTo = &effectiveTo.Time
		}
		if !candidate.IsEffectiveAt(effectiveAt) {
			continue
		}
		selected = candidate
		count++
	}
	if err := rows.Err(); err != nil {
		return mapping.Mapping{}, fmt.Errorf("postgres mapping: read effective mappings: %w", err)
	}
	if count == 0 {
		return mapping.Mapping{}, mapping.ErrMappingNotFound
	}
	if count > 1 {
		return mapping.Mapping{}, fmt.Errorf("%w: multiple active mappings overlap at %s", mapping.ErrInvalidMapping, effectiveAt.UTC().Format(time.RFC3339Nano))
	}
	return selected, nil
}

func (s *IdentityMappingStore) EffectiveDerivedMapping(ctx context.Context, tenant identity.TenantContext, financialEventCode string, effectiveAt time.Time) (mapping.DerivedMapping, error) {
	if s == nil || s.pool == nil {
		return mapping.DerivedMapping{}, errors.New("postgres mapping: store is not configured")
	}
	if tenant.CompanyID == uuid.Nil || tenant.TenantID == "" || financialEventCode == "" || effectiveAt.IsZero() {
		return mapping.DerivedMapping{}, mapping.ErrDerivedMappingNotFound
	}
	rows, err := s.pool.Query(ctx, `
		SELECT CASE scope_type WHEN 'COMPANY' THEN 3 WHEN 'TENANT' THEN 2 ELSE 1 END,
		       id, mapping_id, version, financial_event_code, functional_currency,
		       COALESCE(exchange_rate_source, ''), journal_template,
		       COALESCE(knowledge_release_id, '00000000-0000-0000-0000-000000000000'::uuid),
		       effective_from, effective_to
		FROM ufis_accounting_mappings
		WHERE financial_event_code=$1
		  AND is_active
		  AND NOT EXISTS (
		      SELECT 1 FROM ufis_admin_versions v
		      WHERE v.dictionary_type='MAPPING' AND v.version_id=ufis_accounting_mappings.id
		        AND v.status IN ('SUSPENDED','RETIRED','SUPERSEDED')
		  )
		  AND effective_from <= $2
		  AND (effective_to IS NULL OR $2 < effective_to)
		  AND (
		      (scope_type='COMPANY' AND tenant_id=$3 AND company_id=$4)
		      OR (scope_type='TENANT' AND tenant_id=$3 AND company_id IS NULL)
		      OR (scope_type='GLOBAL' AND tenant_id IS NULL AND company_id IS NULL)
		  )
		ORDER BY CASE scope_type WHEN 'COMPANY' THEN 3 WHEN 'TENANT' THEN 2 ELSE 1 END DESC,
		         effective_from DESC, mapping_id ASC, version DESC
		LIMIT 2`, financialEventCode, effectiveAt, tenant.TenantID, tenant.CompanyID)
	if err != nil {
		return mapping.DerivedMapping{}, fmt.Errorf("postgres mapping: select derived mapping: %w", err)
	}
	defer rows.Close()

	var selected mapping.DerivedMapping
	var selectedPrecedence int
	selectedCount := 0
	for rows.Next() {
		var candidate mapping.DerivedMapping
		var effectiveTo sql.NullTime
		var scopePrecedence int
		if err := rows.Scan(&scopePrecedence, &candidate.ID, &candidate.MappingID, &candidate.Version, &candidate.FinancialEventCode,
			&candidate.FunctionalCurrency, &candidate.ExchangeRateSource, &candidate.JournalTemplate,
			&candidate.KnowledgeReleaseID, &candidate.EffectiveFrom, &effectiveTo); err != nil {
			return mapping.DerivedMapping{}, fmt.Errorf("postgres mapping: read derived mapping: %w", err)
		}
		if effectiveTo.Valid {
			v := effectiveTo.Time
			candidate.EffectiveTo = &v
		}
		if selectedCount == 0 {
			selected = candidate
			selectedPrecedence = scopePrecedence
			selectedCount = 1
			continue
		}
		if scopePrecedence == selectedPrecedence {
			return mapping.DerivedMapping{}, fmt.Errorf("%w: multiple active derived mappings overlap at %s", mapping.ErrInvalidMapping, effectiveAt.UTC().Format(time.RFC3339Nano))
		}
		// Rows are ordered from most to least specific. Lower-precedence
		// tenant/global mappings are fallback candidates, not ambiguities.
		break
	}
	if err := rows.Err(); err != nil {
		return mapping.DerivedMapping{}, fmt.Errorf("postgres mapping: read derived mappings: %w", err)
	}
	if selectedCount == 0 {
		return mapping.DerivedMapping{}, mapping.ErrDerivedMappingNotFound
	}
	return selected, nil
}
