package orchestration

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/rules"
)

const zeroUUIDLiteral = "00000000-0000-0000-0000-000000000000"

// RulesStore implements rules.RulesStore using the effective-dated UFIS
// financial rules and knowledge-release tables.
type RulesStore struct{ pool *pgxpool.Pool }

// NewRulesStore constructs the PostgreSQL-backed financial-rules store.
func NewRulesStore(pool *pgxpool.Pool) (*RulesStore, error) {
	if pool == nil {
		return nil, errors.New("postgres rules: pool is required")
	}
	return &RulesStore{pool: pool}, nil
}

// EffectiveRule selects the rule effective at effectiveAt using the published
// scope precedence COMPANY > TENANT > GLOBAL. No rule is a fail-closed error;
// two rules with the same winning precedence are an ambiguous configuration.
func (s *RulesStore) EffectiveRule(ctx context.Context, scope rules.Scope, eventCode string, effectiveAt time.Time) (rules.Rule, error) {
	if s == nil || s.pool == nil {
		return rules.Rule{}, errors.New("postgres rules: store is not configured")
	}
	if strings.TrimSpace(eventCode) == "" || effectiveAt.IsZero() {
		return rules.Rule{}, fmt.Errorf("%w: event code and effective time are required", rules.ErrRuleNotFound)
	}
	if err := scope.Validate(); err != nil {
		return rules.Rule{}, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, rule_id, version, name_ar, description, event_code,
		       eligibility_predicate, recognition_basis, measurement_basis,
		       reason_code, outcome, reversal_policy, scope_type,
		       COALESCE(tenant_id, '') AS tenant_id,
		       COALESCE(company_id, '`+zeroUUIDLiteral+`'::uuid) AS company_id,
		       COALESCE(knowledge_release_id, '`+zeroUUIDLiteral+`'::uuid) AS knowledge_release_id,
		       effective_from, effective_to, is_active
		FROM ufis_financial_rules
		WHERE event_code=$1
		  AND is_active
		  AND NOT EXISTS (
		      SELECT 1 FROM ufis_admin_versions v
		      WHERE v.dictionary_type='RULE' AND v.version_id=ufis_financial_rules.id
		        AND v.status IN ('SUSPENDED','RETIRED','SUPERSEDED')
		  )
		  AND effective_from <= $2
		  AND (effective_to IS NULL OR $2 < effective_to)
		  AND (
		      (scope_type='COMPANY' AND tenant_id=$3 AND company_id=$4)
		      OR (scope_type='TENANT' AND tenant_id=$3 AND company_id IS NULL)
		      OR (scope_type='GLOBAL' AND tenant_id IS NULL AND company_id IS NULL)
		  )
		ORDER BY CASE scope_type
		             WHEN 'COMPANY' THEN 3
		             WHEN 'TENANT' THEN 2
		             ELSE 1
		         END DESC,
		         effective_from DESC, rule_id ASC, version DESC
		LIMIT 2`, strings.TrimSpace(eventCode), effectiveAt, strings.TrimSpace(scope.TenantID), scope.CompanyID)
	if err != nil {
		return rules.Rule{}, fmt.Errorf("postgres rules: select effective rule: %w", err)
	}
	defer rows.Close()

	var selected rules.Rule
	var selectedPrecedence int
	count := 0
	for rows.Next() {
		candidate, err := scanRule(rows)
		if err != nil {
			return rules.Rule{}, err
		}
		precedence := candidate.ScopeType.Precedence()
		if count == 0 {
			selected = candidate
			selectedPrecedence = precedence
		} else if precedence == selectedPrecedence {
			return rules.Rule{}, fmt.Errorf("%w: multiple %s rules effective at %s for %s",
				rules.ErrAmbiguousRule, candidate.ScopeType, effectiveAt.UTC().Format(time.RFC3339Nano), eventCode)
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return rules.Rule{}, fmt.Errorf("postgres rules: read effective rule: %w", err)
	}
	if count == 0 {
		return rules.Rule{}, fmt.Errorf("%w: event_code=%s effective_at=%s",
			rules.ErrRuleNotFound, eventCode, effectiveAt.UTC().Format(time.RFC3339Nano))
	}
	return selected, nil
}

// PinnedRule loads the historical rule/version explicitly carried by a saved
// derivation. It ignores the active-for-new-work flag but still checks scope
// and half-open effective dates.
func (s *RulesStore) PinnedRule(ctx context.Context, scope rules.Scope, eventCode, ruleID, version string, effectiveAt time.Time) (rules.Rule, error) {
	if s == nil || s.pool == nil || strings.TrimSpace(eventCode) == "" || strings.TrimSpace(ruleID) == "" || strings.TrimSpace(version) == "" || effectiveAt.IsZero() {
		return rules.Rule{}, fmt.Errorf("%w: pinned rule identity and effective time are required", rules.ErrRuleNotFound)
	}
	if err := scope.Validate(); err != nil {
		return rules.Rule{}, err
	}
	rows, err := s.pool.Query(ctx, `SELECT id,rule_id,version,name_ar,description,event_code,eligibility_predicate,
		recognition_basis,measurement_basis,reason_code,outcome,reversal_policy,scope_type,
		COALESCE(tenant_id,''),COALESCE(company_id,'`+zeroUUIDLiteral+`'::uuid),
		COALESCE(knowledge_release_id,'`+zeroUUIDLiteral+`'::uuid),effective_from,effective_to,is_active
		FROM ufis_financial_rules WHERE event_code=$1 AND rule_id=$2 AND version=$3
		AND effective_from<=$4 AND (effective_to IS NULL OR $4<effective_to)
		AND ((scope_type='COMPANY' AND tenant_id=$5 AND company_id=$6)
		 OR (scope_type='TENANT' AND tenant_id=$5 AND company_id IS NULL)
		 OR (scope_type='GLOBAL' AND tenant_id IS NULL AND company_id IS NULL))
		ORDER BY id LIMIT 2`, strings.TrimSpace(eventCode), strings.TrimSpace(ruleID), strings.TrimSpace(version), effectiveAt,
		strings.TrimSpace(scope.TenantID), scope.CompanyID)
	if err != nil {
		return rules.Rule{}, fmt.Errorf("postgres rules: select pinned rule: %w", err)
	}
	defer rows.Close()
	var selected rules.Rule
	selectedPrecedence, count := 0, 0
	for rows.Next() {
		candidate, err := scanRule(rows)
		if err != nil {
			return rules.Rule{}, err
		}
		if !candidate.AppliesTo(scope) {
			continue
		}
		precedence := candidate.ScopeType.Precedence()
		if precedence > selectedPrecedence {
			selected, selectedPrecedence, count = candidate, precedence, 1
		} else if precedence == selectedPrecedence {
			count++
		}
	}
	if err := rows.Err(); err != nil {
		return rules.Rule{}, err
	}
	if count != 1 {
		return rules.Rule{}, fmt.Errorf("%w: expected one pinned %s/%s rule, found %d", rules.ErrRuleNotFound, ruleID, version, count)
	}
	return selected, nil
}

func scanRule(rows pgx.Rows) (rules.Rule, error) {
	var candidate rules.Rule
	var outcome, reversalPolicy, scopeType string
	var effectiveTo sql.NullTime
	if err := rows.Scan(
		&candidate.ID, &candidate.RuleID, &candidate.Version, &candidate.NameAr,
		&candidate.Description, &candidate.EventCode, &candidate.EligibilityPredicate,
		&candidate.RecognitionBasis, &candidate.MeasurementBasis, &candidate.ReasonCode,
		&outcome, &reversalPolicy, &scopeType, &candidate.TenantID, &candidate.CompanyID,
		&candidate.KnowledgeReleaseID, &candidate.EffectiveFrom, &effectiveTo, &candidate.IsActive,
	); err != nil {
		return rules.Rule{}, fmt.Errorf("postgres rules: read effective rule: %w", err)
	}
	if effectiveTo.Valid {
		value := effectiveTo.Time
		candidate.EffectiveTo = &value
	}
	candidate.Outcome = contracts.DerivationOutcome(outcome)
	candidate.ReversalPolicy = rules.ReversalPolicy(reversalPolicy)
	candidate.ScopeType = rules.ScopeType(scopeType)
	if err := candidate.Validate(); err != nil {
		return rules.Rule{}, fmt.Errorf("postgres rules: invalid effective rule: %w", err)
	}
	return candidate, nil
}

// KnowledgeRelease loads the pinned release by id. Historical releases remain
// readable even when they are no longer active for new selections.
func (s *RulesStore) KnowledgeRelease(ctx context.Context, id uuid.UUID) (rules.KnowledgeRelease, error) {
	if s == nil || s.pool == nil {
		return rules.KnowledgeRelease{}, errors.New("postgres rules: store is not configured")
	}
	if id == uuid.Nil {
		return rules.KnowledgeRelease{}, rules.ErrKnowledgeReleaseNotFound
	}
	var release rules.KnowledgeRelease
	var scopeType string
	var effectiveTo sql.NullTime
	err := s.pool.QueryRow(ctx, `
		SELECT id, release_code, event_dictionary_version, data_dictionary_version,
		       financial_rules_version, accounting_mapping_version,
		       contract_schema_version, scope_type,
		       COALESCE(tenant_id, '') AS tenant_id,
		       COALESCE(company_id, '`+zeroUUIDLiteral+`'::uuid) AS company_id,
		       effective_from, effective_to, is_active
		FROM ufis_knowledge_releases
		WHERE id=$1`, id).Scan(
		&release.ID, &release.ReleaseCode, &release.EventDictionaryVersion,
		&release.DataDictionaryVersion, &release.FinancialRulesVersion,
		&release.AccountingMappingVersion, &release.ContractSchemaVersion,
		&scopeType, &release.TenantID, &release.CompanyID,
		&release.EffectiveFrom, &effectiveTo, &release.IsActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return rules.KnowledgeRelease{}, fmt.Errorf("%w: %s", rules.ErrKnowledgeReleaseNotFound, id)
	}
	if err != nil {
		return rules.KnowledgeRelease{}, fmt.Errorf("postgres rules: load knowledge release: %w", err)
	}
	if effectiveTo.Valid {
		value := effectiveTo.Time
		release.EffectiveTo = &value
	}
	release.ScopeType = rules.ScopeType(scopeType)
	if err := release.Validate(); err != nil {
		return rules.KnowledgeRelease{}, fmt.Errorf("postgres rules: invalid knowledge release: %w", err)
	}
	return release, nil
}
