package orchestration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/derivation"
	"github.com/osmai4603-collab/accountant_integration/internal/rules"
)

type DerivationPlanStore struct {
	pool     *pgxpool.Pool
	releases *RulesStore
}

func NewDerivationPlanStore(pool *pgxpool.Pool) (*DerivationPlanStore, error) {
	if pool == nil {
		return nil, errors.New("postgres derivation plan: pool is required")
	}
	r, err := NewRulesStore(pool)
	if err != nil {
		return nil, err
	}
	return &DerivationPlanStore{pool: pool, releases: r}, nil
}

// EffectivePlan resolves one effective-dated event plan by COMPANY > TENANT > GLOBAL.
func (s *DerivationPlanStore) EffectivePlan(ctx context.Context, event contracts.EconomicEvent) (derivation.DerivationInput, error) {
	company, err := uuid.Parse(strings.TrimSpace(event.Envelope.CompanyID))
	if err != nil {
		return derivation.DerivationInput{}, fmt.Errorf("postgres derivation plan: company id: %w", err)
	}
	at := event.Envelope.EffectiveAt
	if at.IsZero() {
		return derivation.DerivationInput{}, derivation.ErrPlanNotFound
	}
	rows, err := s.pool.Query(ctx, `SELECT rule_id,rule_version,reason_code,knowledge_release_id,posting_policy,derivative_specs,scope_type
	 FROM ufis_derivation_plans WHERE operational_event_type=$1 AND is_active AND effective_from<=$2 AND (effective_to IS NULL OR $2<effective_to)
	 AND ((scope_type='COMPANY' AND tenant_id=$3 AND company_id=$4) OR (scope_type='TENANT' AND tenant_id=$3 AND company_id IS NULL) OR (scope_type='GLOBAL' AND tenant_id IS NULL AND company_id IS NULL))
	 ORDER BY CASE scope_type WHEN 'COMPANY' THEN 3 WHEN 'TENANT' THEN 2 ELSE 1 END DESC,effective_from DESC,id LIMIT 2`, event.Envelope.EventType, at, event.Envelope.TenantID, company)
	if err != nil {
		return derivation.DerivationInput{}, fmt.Errorf("postgres derivation plan: select effective plan: %w", err)
	}
	defer rows.Close()
	var ruleID, ruleVersion, reason, policy, scope string
	var releaseID uuid.UUID
	var raw []byte
	count := 0
	precedence := 0
	for rows.Next() {
		var rid, rver, why, p, sc string
		var rel uuid.UUID
		var specs []byte
		if err := rows.Scan(&rid, &rver, &why, &rel, &p, &specs, &sc); err != nil {
			return derivation.DerivationInput{}, err
		}
		rank := map[string]int{"COMPANY": 3, "TENANT": 2, "GLOBAL": 1}[sc]
		if count > 0 && rank == precedence {
			return derivation.DerivationInput{}, fmt.Errorf("%w: ambiguous derivation plans", derivation.ErrInvalidDerivationInput)
		}
		if count == 0 {
			ruleID, ruleVersion, reason, releaseID, policy, raw, scope = rid, rver, why, rel, p, specs, sc
			precedence = rank
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return derivation.DerivationInput{}, err
	}
	if count == 0 {
		return derivation.DerivationInput{}, derivation.ErrPlanNotFound
	}
	var specs []derivation.DerivativeSpec
	if err := json.Unmarshal(raw, &specs); err != nil {
		return derivation.DerivationInput{}, fmt.Errorf("postgres derivation plan: decode template: %w", err)
	}
	release, err := s.releases.KnowledgeRelease(ctx, releaseID)
	if err != nil {
		return derivation.DerivationInput{}, err
	}
	if at.Before(release.EffectiveFrom) || release.EffectiveTo != nil && !at.Before(*release.EffectiveTo) ||
		!release.AppliesTo(rules.Scope{TenantID: event.Envelope.TenantID, CompanyID: company}) {
		return derivation.DerivationInput{}, fmt.Errorf("%w: release does not apply to event", derivation.ErrInvalidDerivationInput)
	}
	for i := range specs {
		if specs[i].PostingPolicy == "" {
			specs[i].PostingPolicy = contracts.PostingPolicy(policy)
		} else if !specs[i].PostingPolicy.Valid() {
			return derivation.DerivationInput{}, fmt.Errorf("%w: invalid posting policy %q", derivation.ErrInvalidDerivationInput, specs[i].PostingPolicy)
		}
	}
	_ = scope
	return derivation.DerivationInput{Rule: derivation.RuleRef{ID: ruleID, Version: ruleVersion, ReasonCode: reason}, KnowledgeRelease: derivation.KnowledgeRelease{ID: release.ID.String(), EventDictionaryVersion: release.EventDictionaryVersion, DataDictionaryVersion: release.DataDictionaryVersion, FinancialRulesVersion: release.FinancialRulesVersion, AccountingMappingVersion: release.AccountingMappingVersion, ContractSchemaVersion: release.ContractSchemaVersion}, DecidedAt: event.Envelope.ReceivedAt, Derivatives: specs}, nil
}

var _ derivation.PlanSource = (*DerivationPlanStore)(nil)
