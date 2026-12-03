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
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/rules"
	"github.com/shopspring/decimal"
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
	return persistRuleEvaluation(ctx, s.pool, evaluation)
}

// SaveEvaluationAndStatus atomically records immutable rule evidence and moves
// the derived event into the corresponding non-posted state. A replay never
// resets a child that has already advanced through posting.
func (s *RulesStore) SaveEvaluationAndStatus(ctx context.Context, evaluation contracts.RuleEvaluation) error {
	if s == nil || s.pool == nil {
		return errors.New("postgres rules: store is not configured")
	}
	derivedID, err := uuid.Parse(evaluation.DerivedEventID)
	if err != nil {
		return fmt.Errorf("%w: derived event id: %v", rules.ErrInvalidDecision, err)
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("postgres rules: begin evaluation transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := persistRuleEvaluation(ctx, tx, evaluation); err != nil {
		return err
	}
	status := contracts.DerivedStatusPending
	switch evaluation.Outcome {
	case "DEFERRED":
		status = contracts.DerivedStatusDeferred
	case "NOT_APPLICABLE":
		status = contracts.DerivedStatusNotApplicable
	case "ELIGIBLE":
	default:
		return fmt.Errorf("%w: unknown outcome %q", rules.ErrInvalidDecision, evaluation.Outcome)
	}
	if _, err := tx.Exec(ctx, `UPDATE derived_financial_events SET derived_status=$2,updated_at=NOW()
		WHERE derived_event_id=$1 AND derived_status='PENDING'`, derivedID, string(status)); err != nil {
		return fmt.Errorf("postgres rules: update derived event status: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("postgres rules: commit evaluation transaction: %w", err)
	}
	return nil
}

// LoadEvaluations returns the immutable saved decisions for a parent, keyed by
// derived-event ID. Replays use these decisions instead of selecting a newer
// rule and silently changing the original outcome.
func (s *RulesStore) LoadEvaluations(ctx context.Context, parentEventID string) (map[string]contracts.RuleEvaluation, error) {
	if s == nil || s.pool == nil || strings.TrimSpace(parentEventID) == "" {
		return nil, errors.New("postgres rules: store and parent event ID are required")
	}
	rows, err := s.pool.Query(ctx, `SELECT r.id,r.derived_event_id,r.outcome,r.reason_code,r.rule_id,r.rule_version,
		r.knowledge_release_id,r.event_dictionary_version,r.data_dictionary_version,r.financial_rules_version,
		r.accounting_mapping_version,r.contract_schema_version,r.measured_currency,r.measured_amount::text,r.evaluated_at
		FROM derived_rule_evaluations r JOIN derived_financial_events d USING (derived_event_id)
		WHERE d.parent_event_id=$1 ORDER BY d.derived_seq,r.derived_event_id`, parentEventID)
	if err != nil {
		return nil, fmt.Errorf("postgres rules: load evaluations: %w", err)
	}
	defer rows.Close()
	evaluations := make(map[string]contracts.RuleEvaluation)
	for rows.Next() {
		var evaluation contracts.RuleEvaluation
		var releaseID uuid.UUID
		var currency string
		var amount sql.NullString
		if err := rows.Scan(&evaluation.ID, &evaluation.DerivedEventID, &evaluation.Outcome, &evaluation.ReasonCode,
			&evaluation.RuleID, &evaluation.RuleVersion, &releaseID, &evaluation.EventDictionaryVersion,
			&evaluation.DataDictionaryVersion, &evaluation.FinancialRulesVersion, &evaluation.AccountingMappingVersion,
			&evaluation.ContractSchemaVersion, &currency, &amount, &evaluation.EvaluatedAt); err != nil {
			return nil, fmt.Errorf("postgres rules: scan evaluation: %w", err)
		}
		evaluation.KnowledgeReleaseID = releaseID.String()
		if amount.Valid {
			parsed, err := decimal.NewFromString(amount.String)
			if err != nil {
				return nil, fmt.Errorf("postgres rules: parse measured amount: %w", err)
			}
			evaluation.MeasuredAmount, err = contracts.NewMoney(parsed, currency)
			if err != nil {
				return nil, fmt.Errorf("postgres rules: validate measured amount: %w", err)
			}
		}
		evaluations[evaluation.DerivedEventID] = evaluation
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres rules: read evaluations: %w", err)
	}
	return evaluations, nil
}

type ruleEvaluationQuerier interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func persistRuleEvaluation(ctx context.Context, db ruleEvaluationQuerier, evaluation contracts.RuleEvaluation) error {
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
	tag, err := db.Exec(ctx, `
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
	var existingCurrency string
	var existingAmount sql.NullString
	var existingRelease uuid.UUID
	var evaluatedAt time.Time
	err = db.QueryRow(ctx, `SELECT id,outcome,reason_code,rule_id,rule_version,knowledge_release_id,
	 event_dictionary_version,data_dictionary_version,financial_rules_version,accounting_mapping_version,
	 contract_schema_version,measured_currency,measured_amount::text,evaluated_at FROM derived_rule_evaluations WHERE derived_event_id=$1`, derivedID).
		Scan(&existingID, &outcome, &reason, &ruleID, &version, &existingRelease, &ed, &dd, &fr, &am, &cs,
			&existingCurrency, &existingAmount, &evaluatedAt)
	if err != nil {
		return fmt.Errorf("postgres rules: read evaluation: %w", err)
	}
	amountMatches := !existingAmount.Valid && evaluation.Outcome != "ELIGIBLE"
	if existingAmount.Valid && evaluation.Outcome == "ELIGIBLE" {
		parsed, parseErr := decimal.NewFromString(existingAmount.String)
		amountMatches = parseErr == nil && parsed.Equal(evaluation.MeasuredAmount.Amount()) && existingCurrency == currency
	}
	if existingID != id || outcome != evaluation.Outcome || reason != evaluation.ReasonCode || ruleID != evaluation.RuleID ||
		version != evaluation.RuleVersion || existingRelease != releaseID || ed != evaluation.EventDictionaryVersion ||
		dd != evaluation.DataDictionaryVersion || fr != evaluation.FinancialRulesVersion || am != evaluation.AccountingMappingVersion ||
		cs != evaluation.ContractSchemaVersion || !evaluatedAt.Equal(evaluation.EvaluatedAt) || !amountMatches {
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
