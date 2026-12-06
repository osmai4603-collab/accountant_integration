package orchestration

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/derivation"
	"github.com/shopspring/decimal"
)

// ErrDerivationReplayConflict means a derivation row with the same semantic
// identity already exists but its immutable derivation evidence differs from
// the result being saved. An identical replay is a successful no-op; a
// conflicting replay fails closed instead of overwriting evidence.
var ErrDerivationReplayConflict = errors.New("postgres derivation: replay conflicts with persisted derivation")

// DerivationStore persists derivation decisions and derived financial events.
// Rows are written in one transaction, decisions first, so the parent decision
// evidence exists before any derived event that references it.
type DerivationStore struct{ pool *pgxpool.Pool }

func NewDerivationStore(pool *pgxpool.Pool) (*DerivationStore, error) {
	if pool == nil {
		return nil, errors.New("postgres derivation: pool is required")
	}
	return &DerivationStore{pool: pool}, nil
}

// Save persists a complete derivation result atomically.
//
// Replay behavior: re-saving the same result is idempotent for decision and
// event derivation evidence. Mutable lifecycle fields (derived_status,
// mapping_id, mapping_version, reversal_of_event_id) and the display-only
// derived_seq are not compared, so replay after later posting/mapping does not
// reset or overwrite them. A replay with different immutable evidence (for
// example a different amount for the same semantic sub-idempotency key) returns
// ErrDerivationReplayConflict. Duplicate semantic identities within the same
// batch are rejected by DerivationResult.Validate with
// contracts.ErrDerivationIdentityCollision before any write occurs.
func (s *DerivationStore) Save(ctx context.Context, result derivation.DerivationResult) error {
	if s == nil || s.pool == nil {
		return errors.New("postgres derivation: store is not configured")
	}
	if err := result.Validate(); err != nil {
		return fmt.Errorf("postgres derivation: validate result: %w", err)
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("postgres derivation: begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, decision := range result.AllDecisions() {
		if err := insertDerivationDecision(ctx, tx, decision); err != nil {
			return err
		}
	}
	for _, event := range result.Events {
		if err := insertDerivedFinancialEvent(ctx, tx, event); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("postgres derivation: commit transaction: %w", err)
	}
	return nil
}

// HasParent reports whether immutable derivation evidence already marks an
// event as a UFIS-owned workflow. The worker uses it to resume the correct
// path even if a rollout's event-type allowlist changes.
func (s *DerivationStore) HasParent(ctx context.Context, parentEventID string) (bool, error) {
	if s == nil || s.pool == nil || strings.TrimSpace(parentEventID) == "" {
		return false, errors.New("postgres derivation: store and parent event ID are required")
	}
	var exists bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM derivation_decisions WHERE parent_event_id=$1)`, parentEventID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("postgres derivation: check parent evidence: %w", err)
	}
	return exists, nil
}

// Load rehydrates immutable derivation evidence for replay. Mutable child
// statuses are loaded as observations but Save is never called for a rehydrated
// result, so the worker cannot reset progressed lifecycle state.
func (s *DerivationStore) Load(ctx context.Context, parentEventID string) (derivation.DerivationResult, bool, error) {
	if s == nil || s.pool == nil || strings.TrimSpace(parentEventID) == "" {
		return derivation.DerivationResult{}, false, errors.New("postgres derivation: store and parent event ID are required")
	}
	rows, err := s.pool.Query(ctx, `SELECT id,parent_event_id,parent_idempotency_key,sub_idempotency_key,outcome,derived_count,
		rule_id,rule_version,reason_code,knowledge_release_id,event_dictionary_version,data_dictionary_version,contract_schema_version,decided_at
		FROM derivation_decisions WHERE parent_event_id=$1 ORDER BY (sub_idempotency_key='') DESC,sub_idempotency_key`, parentEventID)
	if err != nil {
		return derivation.DerivationResult{}, false, fmt.Errorf("postgres derivation: load decisions: %w", err)
	}
	defer rows.Close()
	var result derivation.DerivationResult
	var found bool
	for rows.Next() {
		var decision contracts.DerivationDecision
		var outcome string
		var releaseID uuid.UUID
		if err := rows.Scan(&decision.ID, &decision.ParentEventID, &decision.ParentIdempotencyKey, &decision.SubIdempotencyKey,
			&outcome, &decision.DerivedCount, &decision.RuleID, &decision.RuleVersion, &decision.ReasonCode, &releaseID,
			&decision.EventDictionaryVersion, &decision.DataDictionaryVersion, &decision.ContractSchemaVersion, &decision.DecidedAt); err != nil {
			return derivation.DerivationResult{}, false, err
		}
		decision.Outcome = contracts.DerivationOutcome(outcome)
		decision.KnowledgeReleaseID = releaseID.String()
		if !found || decision.SubIdempotencyKey == "" {
			if found && result.Decision.SubIdempotencyKey == "" {
				result.SupportingDecisions = append(result.SupportingDecisions, decision)
			} else {
				result.Decision = decision
			}
		} else {
			result.SupportingDecisions = append(result.SupportingDecisions, decision)
		}
		found = true
	}
	if err := rows.Err(); err != nil {
		return derivation.DerivationResult{}, false, fmt.Errorf("postgres derivation: read decisions: %w", err)
	}
	if !found {
		return derivation.DerivationResult{}, false, nil
	}
	rows.Close()
	eventRows, err := s.pool.Query(ctx, `SELECT derived_event_id,parent_event_id,parent_idempotency_key,sub_idempotency_key,
		tenant_id,company_id,ledger_id,source_system,financial_event_code,source_line_key,semantic_target_key,business_discriminator,
		derived_seq,rule_id,rule_version,mapping_id,mapping_version,knowledge_release_id,event_dictionary_version,
		data_dictionary_version,contract_schema_version,derivation_decision_id,reversal_of_event_id,derived_status,
		currency,amount::text,occurred_at,effective_at,posting_set_id,posting_policy
		FROM derived_financial_events WHERE parent_event_id=$1 ORDER BY derived_seq,derived_event_id`, parentEventID)
	if err != nil {
		return derivation.DerivationResult{}, false, fmt.Errorf("postgres derivation: load derived events: %w", err)
	}
	defer eventRows.Close()
	for eventRows.Next() {
		var event contracts.DerivedFinancialEvent
		var companyID, releaseID, decisionID uuid.UUID
		var reversalID, postingSetID *uuid.UUID
		var postingPolicy sql.NullString
		var status string
		var currency, amountText string
		if err := eventRows.Scan(&event.DerivedEventID, &event.ParentEventID, &event.ParentIdempotencyKey, &event.SubIdempotencyKey,
			&event.TenantID, &companyID, &event.LedgerID, &event.SourceSystem, &event.FinancialEventCode, &event.SourceLineKey,
			&event.SemanticTargetKey, &event.BusinessDiscriminator, &event.DerivedSeq, &event.RuleID, &event.RuleVersion,
			&event.MappingID, &event.MappingVersion, &releaseID, &event.EventDictionaryVersion, &event.DataDictionaryVersion,
			&event.ContractSchemaVersion, &decisionID, &reversalID, &status, &currency, &amountText, &event.OccurredAt, &event.EffectiveAt,
			&postingSetID, &postingPolicy); err != nil {
			return derivation.DerivationResult{}, false, err
		}
		amount, err := decimal.NewFromString(amountText)
		if err != nil {
			return derivation.DerivationResult{}, false, fmt.Errorf("postgres derivation: parse amount: %w", err)
		}
		event.Amount, err = contracts.NewMoney(amount, currency)
		if err != nil {
			return derivation.DerivationResult{}, false, fmt.Errorf("postgres derivation: validate amount: %w", err)
		}
		event.CompanyID, event.KnowledgeReleaseID, event.DerivationDecisionID = companyID.String(), releaseID.String(), decisionID.String()
		event.Status = contracts.DerivedEventStatus(status)
		event.Currency = currency
		if reversalID != nil {
			event.ReversalOfEventID = reversalID.String()
		}
		if postingSetID != nil {
			event.PostingSetID = postingSetID.String()
		}
		if postingPolicy.Valid {
			event.PostingPolicy = contracts.PostingPolicy(postingPolicy.String)
		}
		result.Events = append(result.Events, event)
	}
	if err := eventRows.Err(); err != nil {
		return derivation.DerivationResult{}, false, err
	}
	if err := result.Validate(); err != nil {
		return derivation.DerivationResult{}, false, fmt.Errorf("postgres derivation: persisted evidence is invalid: %w", err)
	}
	return result, true, nil
}

func insertDerivationDecision(ctx context.Context, tx pgx.Tx, decision contracts.DerivationDecision) error {
	decisionID, err := uuid.Parse(decision.ID)
	if err != nil {
		return fmt.Errorf("postgres derivation: invalid decision ID %q: %w", decision.ID, err)
	}
	releaseID, err := uuid.Parse(decision.KnowledgeReleaseID)
	if err != nil {
		return fmt.Errorf("postgres derivation: invalid knowledge release ID %q: %w", decision.KnowledgeReleaseID, err)
	}
	var returned uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO derivation_decisions (
			id, parent_event_id, parent_idempotency_key, sub_idempotency_key,
			outcome, derived_count, rule_id, rule_version, reason_code,
			knowledge_release_id, event_dictionary_version, data_dictionary_version,
			contract_schema_version, decided_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
		ON CONFLICT (parent_event_id, sub_idempotency_key) DO UPDATE
		SET sub_idempotency_key = EXCLUDED.sub_idempotency_key
		WHERE derivation_decisions.id = EXCLUDED.id
		  AND derivation_decisions.parent_idempotency_key = EXCLUDED.parent_idempotency_key
		  AND derivation_decisions.outcome = EXCLUDED.outcome
		  AND derivation_decisions.derived_count = EXCLUDED.derived_count
		  AND derivation_decisions.rule_id = EXCLUDED.rule_id
		  AND derivation_decisions.rule_version = EXCLUDED.rule_version
		  AND derivation_decisions.reason_code = EXCLUDED.reason_code
		  AND derivation_decisions.knowledge_release_id = EXCLUDED.knowledge_release_id
		  AND derivation_decisions.event_dictionary_version = EXCLUDED.event_dictionary_version
		  AND derivation_decisions.data_dictionary_version = EXCLUDED.data_dictionary_version
		  AND derivation_decisions.contract_schema_version = EXCLUDED.contract_schema_version
		RETURNING id`,
		decisionID, decision.ParentEventID, decision.ParentIdempotencyKey, decision.SubIdempotencyKey,
		string(decision.Outcome), decision.DerivedCount, decision.RuleID, decision.RuleVersion, decision.ReasonCode,
		releaseID, decision.EventDictionaryVersion, decision.DataDictionaryVersion,
		decision.ContractSchemaVersion, decision.DecidedAt,
	).Scan(&returned)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: decision %s for parent %s and sub-key %q",
			ErrDerivationReplayConflict, decision.ID, decision.ParentEventID, decision.SubIdempotencyKey)
	}
	if err != nil {
		return fmt.Errorf("postgres derivation: persist decision %s: %w", decision.ID, err)
	}
	return nil
}

func insertDerivedFinancialEvent(ctx context.Context, tx pgx.Tx, event contracts.DerivedFinancialEvent) error {
	eventID, err := uuid.Parse(event.DerivedEventID)
	if err != nil {
		return fmt.Errorf("postgres derivation: invalid derived event ID %q: %w", event.DerivedEventID, err)
	}
	companyID, err := uuid.Parse(event.CompanyID)
	if err != nil {
		return fmt.Errorf("postgres derivation: invalid company ID %q: %w", event.CompanyID, err)
	}
	releaseID, err := uuid.Parse(event.KnowledgeReleaseID)
	if err != nil {
		return fmt.Errorf("postgres derivation: invalid knowledge release ID %q: %w", event.KnowledgeReleaseID, err)
	}
	decisionID, err := uuid.Parse(event.DerivationDecisionID)
	if err != nil {
		return fmt.Errorf("postgres derivation: invalid decision ID %q: %w", event.DerivationDecisionID, err)
	}
	var reversalID any
	if event.ReversalOfEventID != "" {
		parsed, err := uuid.Parse(event.ReversalOfEventID)
		if err != nil {
			return fmt.Errorf("postgres derivation: invalid reversal event ID %q: %w", event.ReversalOfEventID, err)
		}
		reversalID = parsed
	}
	var postingSetID any
	if event.PostingSetID != "" {
		parsed, err := uuid.Parse(event.PostingSetID)
		if err != nil {
			return fmt.Errorf("postgres derivation: invalid posting set ID %q: %w", event.PostingSetID, err)
		}
		postingSetID = parsed
	}
	var postingPolicy any
	if event.PostingPolicy != "" {
		if !event.PostingPolicy.Valid() {
			return fmt.Errorf("postgres derivation: invalid posting policy %q", event.PostingPolicy)
		}
		postingPolicy = string(event.PostingPolicy)
	}

	var returned uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO derived_financial_events (
			derived_event_id, parent_event_id, parent_idempotency_key, sub_idempotency_key,
			tenant_id, company_id, ledger_id, source_system,
			financial_event_code, source_line_key, semantic_target_key, business_discriminator,
			derived_seq, rule_id, rule_version, mapping_id, mapping_version,
			knowledge_release_id, event_dictionary_version, data_dictionary_version,
			contract_schema_version, derivation_decision_id, reversal_of_event_id, posting_set_id, posting_policy,
			derived_status, currency, amount, occurred_at, effective_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,
			$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,$30)
		ON CONFLICT (tenant_id, company_id, parent_event_id, sub_idempotency_key) DO UPDATE
		SET sub_idempotency_key = EXCLUDED.sub_idempotency_key
		WHERE derived_financial_events.derived_event_id = EXCLUDED.derived_event_id
		  AND derived_financial_events.parent_idempotency_key = EXCLUDED.parent_idempotency_key
		  AND derived_financial_events.ledger_id = EXCLUDED.ledger_id
		  AND derived_financial_events.source_system = EXCLUDED.source_system
		  AND derived_financial_events.financial_event_code = EXCLUDED.financial_event_code
		  AND derived_financial_events.source_line_key = EXCLUDED.source_line_key
		  AND derived_financial_events.semantic_target_key = EXCLUDED.semantic_target_key
		  AND derived_financial_events.business_discriminator = EXCLUDED.business_discriminator
		  AND derived_financial_events.rule_id = EXCLUDED.rule_id
		  AND derived_financial_events.rule_version = EXCLUDED.rule_version
		  AND derived_financial_events.knowledge_release_id = EXCLUDED.knowledge_release_id
		  AND derived_financial_events.event_dictionary_version = EXCLUDED.event_dictionary_version
		  AND derived_financial_events.data_dictionary_version = EXCLUDED.data_dictionary_version
		  AND derived_financial_events.contract_schema_version = EXCLUDED.contract_schema_version
		  AND derived_financial_events.derivation_decision_id = EXCLUDED.derivation_decision_id
		  AND derived_financial_events.posting_set_id IS NOT DISTINCT FROM EXCLUDED.posting_set_id
		  AND derived_financial_events.posting_policy IS NOT DISTINCT FROM EXCLUDED.posting_policy
		  AND derived_financial_events.currency = EXCLUDED.currency
		  AND derived_financial_events.amount = EXCLUDED.amount
		  AND derived_financial_events.occurred_at = EXCLUDED.occurred_at
		  AND derived_financial_events.effective_at = EXCLUDED.effective_at
		RETURNING derived_event_id`,
		eventID, event.ParentEventID, event.ParentIdempotencyKey, event.SubIdempotencyKey,
		event.TenantID, companyID, event.LedgerID, event.SourceSystem,
		event.FinancialEventCode, event.SourceLineKey, event.SemanticTargetKey, event.BusinessDiscriminator,
		event.DerivedSeq, event.RuleID, event.RuleVersion, event.MappingID, event.MappingVersion,
		releaseID, event.EventDictionaryVersion, event.DataDictionaryVersion,
		event.ContractSchemaVersion, decisionID, reversalID, postingSetID, postingPolicy,
		string(event.Status), event.Currency, event.Amount.Amount(), event.OccurredAt, event.EffectiveAt,
	).Scan(&returned)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: derived event %s for parent %s and sub-key %q",
			ErrDerivationReplayConflict, event.DerivedEventID, event.ParentEventID, event.SubIdempotencyKey)
	}
	if err != nil {
		return fmt.Errorf("postgres derivation: persist derived event %s: %w", event.DerivedEventID, err)
	}
	return nil
}
