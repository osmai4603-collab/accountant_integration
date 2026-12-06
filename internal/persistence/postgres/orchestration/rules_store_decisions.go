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
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/rules"
	"github.com/shopspring/decimal"
)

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
