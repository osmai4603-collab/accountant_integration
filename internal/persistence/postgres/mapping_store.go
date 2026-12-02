package postgres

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
		SELECT tenant_id, company_id, source_system
		FROM connected_systems
		WHERE source_system=$1 AND tenant_id=$2 AND company_id=$3 AND status='ACTIVE'`,
		sourceSystem, tenantID, companyID).Scan(&binding.TenantID, &binding.CompanyID, &binding.SourceSystem)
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
