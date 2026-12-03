package postgres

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

// SaveDecision persists a validated derivation decision. Saving is append-only:
// replay of the same parent/semantic sub-key returns nil when the evidence is
// identical and fails closed when it differs.
func (s *RulesStore) SaveDecision(ctx context.Context, decision contracts.DerivationDecision) error {
	if s == nil || s.pool == nil {
		return errors.New("postgres rules: store is not configured")
	}
	if err := decision.Validate(); err != nil {
		return fmt.Errorf("%w: %v", rules.ErrInvalidDecision, err)
	}
	decisionID, err := uuid.Parse(decision.ID)
	if err != nil {
		return fmt.Errorf("%w: decision id: %v", rules.ErrInvalidDecision, err)
	}
	releaseID, err := uuid.Parse(decision.KnowledgeReleaseID)
	if err != nil {
		return fmt.Errorf("%w: knowledge release id: %v", rules.ErrInvalidDecision, err)
	}
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO derivation_decisions (
			id, parent_event_id, parent_idempotency_key, sub_idempotency_key,
			outcome, derived_count, rule_id, rule_version, reason_code,
			knowledge_release_id, event_dictionary_version, data_dictionary_version,
			contract_schema_version, decided_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
		ON CONFLICT (parent_event_id, sub_idempotency_key) DO NOTHING`,
		decisionID, decision.ParentEventID, decision.ParentIdempotencyKey,
		decision.SubIdempotencyKey, string(decision.Outcome), decision.DerivedCount,
		decision.RuleID, decision.RuleVersion, decision.ReasonCode, releaseID,
		decision.EventDictionaryVersion, decision.DataDictionaryVersion,
		decision.ContractSchemaVersion, decision.DecidedAt)
	if err != nil {
		return fmt.Errorf("postgres rules: save derivation decision: %w", err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}

	existing, err := s.loadDecision(ctx, decision.ParentEventID, decision.SubIdempotencyKey)
	if err != nil {
		return err
	}
	if !sameDecisionEvidence(existing, decision) {
		return fmt.Errorf("%w: parent %s sub-key %q", rules.ErrDecisionConflict, decision.ParentEventID, decision.SubIdempotencyKey)
	}
	return nil
}

// SaveEvaluation stores immutable rule evidence for one derived event.
func (s *RulesStore) SaveEvaluation(ctx context.Context, evaluation contracts.RuleEvaluation) error {
	if s == nil || s.pool == nil {
		return errors.New("postgres rules: store is not configured")
	}
	if strings.TrimSpace(evaluation.ID) == "" || strings.TrimSpace(evaluation.DerivedEventID) == "" ||
		strings.TrimSpace(evaluation.Outcome) == "" || strings.TrimSpace(evaluation.ReasonCode) == "" || evaluation.EvaluatedAt.IsZero() {
		return fmt.Errorf("%w: incomplete rule evaluation", rules.ErrInvalidDecision)
	}
	id, err := uuid.Parse(evaluation.ID)
	if err != nil {
		return fmt.Errorf("%w: evaluation id: %v", rules.ErrInvalidDecision, err)
	}
	derivedID, err := uuid.Parse(evaluation.DerivedEventID)
	if err != nil {
		return fmt.Errorf("%w: derived event id: %v", rules.ErrInvalidDecision, err)
	}
	releaseID, err := uuid.Parse(evaluation.KnowledgeReleaseID)
	if err != nil {
		return fmt.Errorf("%w: knowledge release id: %v", rules.ErrInvalidDecision, err)
	}
	var amount any
	currency := ""
	if evaluation.Outcome == "ELIGIBLE" {
		if err := evaluation.MeasuredAmount.ValidatePrecision(); err != nil {
			return fmt.Errorf("%w: measured amount: %v", rules.ErrInvalidDecision, err)
		}
		amount, currency = evaluation.MeasuredAmount.Amount(), evaluation.MeasuredAmount.Currency()
	} else if evaluation.Outcome != "DEFERRED" && evaluation.Outcome != "NOT_APPLICABLE" {
		return fmt.Errorf("%w: unknown outcome %q", rules.ErrInvalidDecision, evaluation.Outcome)
	}
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO derived_rule_evaluations (
		 id, derived_event_id, outcome, reason_code, rule_id, rule_version, knowledge_release_id,
		 event_dictionary_version, data_dictionary_version, financial_rules_version,
		 accounting_mapping_version, contract_schema_version, measured_currency, measured_amount, evaluated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		ON CONFLICT (derived_event_id) DO NOTHING`, id, derivedID, evaluation.Outcome, evaluation.ReasonCode,
		evaluation.RuleID, evaluation.RuleVersion, releaseID, evaluation.EventDictionaryVersion,
		evaluation.DataDictionaryVersion, evaluation.FinancialRulesVersion, evaluation.AccountingMappingVersion,
		evaluation.ContractSchemaVersion, currency, amount, evaluation.EvaluatedAt)
	if err != nil {
		return fmt.Errorf("postgres rules: save evaluation: %w", err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	var existingID uuid.UUID
	var outcome, reason, ruleID, version, ed, dd, fr, am, cs string
	var existingRelease uuid.UUID
	var evaluatedAt time.Time
	err = s.pool.QueryRow(ctx, `SELECT id,outcome,reason_code,rule_id,rule_version,knowledge_release_id,
	 event_dictionary_version,data_dictionary_version,financial_rules_version,accounting_mapping_version,
	 contract_schema_version,evaluated_at FROM derived_rule_evaluations WHERE derived_event_id=$1`, derivedID).
		Scan(&existingID, &outcome, &reason, &ruleID, &version, &existingRelease, &ed, &dd, &fr, &am, &cs, &evaluatedAt)
	if err != nil {
		return fmt.Errorf("postgres rules: read evaluation: %w", err)
	}
	if existingID != id || outcome != evaluation.Outcome || reason != evaluation.ReasonCode || ruleID != evaluation.RuleID ||
		version != evaluation.RuleVersion || existingRelease != releaseID || ed != evaluation.EventDictionaryVersion ||
		dd != evaluation.DataDictionaryVersion || fr != evaluation.FinancialRulesVersion || am != evaluation.AccountingMappingVersion ||
		cs != evaluation.ContractSchemaVersion || !evaluatedAt.Equal(evaluation.EvaluatedAt) {
		return fmt.Errorf("%w: derived event %s", rules.ErrDecisionConflict, derivedID)
	}
	return nil
}

func (s *RulesStore) loadDecision(ctx context.Context, parentEventID, subKey string) (contracts.DerivationDecision, error) {
	var decision contracts.DerivationDecision
	var outcome string
	var releaseID uuid.UUID
	err := s.pool.QueryRow(ctx, `
		SELECT id, parent_event_id, parent_idempotency_key, sub_idempotency_key,
		       outcome, derived_count, rule_id, rule_version, reason_code,
		       knowledge_release_id, event_dictionary_version, data_dictionary_version,
		       contract_schema_version, decided_at
		FROM derivation_decisions
		WHERE parent_event_id=$1 AND sub_idempotency_key=$2`, parentEventID, subKey).Scan(
		&decision.ID, &decision.ParentEventID, &decision.ParentIdempotencyKey,
		&decision.SubIdempotencyKey, &outcome, &decision.DerivedCount,
		&decision.RuleID, &decision.RuleVersion, &decision.ReasonCode, &releaseID,
		&decision.EventDictionaryVersion, &decision.DataDictionaryVersion,
		&decision.ContractSchemaVersion, &decision.DecidedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return contracts.DerivationDecision{}, fmt.Errorf("%w: parent %s sub-key %q", rules.ErrDecisionConflict, parentEventID, subKey)
	}
	if err != nil {
		return contracts.DerivationDecision{}, fmt.Errorf("postgres rules: load existing decision: %w", err)
	}
	decision.Outcome = contracts.DerivationOutcome(outcome)
	decision.KnowledgeReleaseID = releaseID.String()
	return decision, nil
}

func sameDecisionEvidence(a, b contracts.DerivationDecision) bool {
	return a.ParentEventID == b.ParentEventID &&
		a.ParentIdempotencyKey == b.ParentIdempotencyKey &&
		a.SubIdempotencyKey == b.SubIdempotencyKey &&
		a.Outcome == b.Outcome &&
		a.DerivedCount == b.DerivedCount &&
		a.RuleID == b.RuleID &&
		a.RuleVersion == b.RuleVersion &&
		a.ReasonCode == b.ReasonCode &&
		a.KnowledgeReleaseID == b.KnowledgeReleaseID &&
		a.EventDictionaryVersion == b.EventDictionaryVersion &&
		a.DataDictionaryVersion == b.DataDictionaryVersion &&
		a.ContractSchemaVersion == b.ContractSchemaVersion
}
