package rules

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
)

// Service is the default Evaluator backed by a RulesStore.
type Service struct {
	store RulesStore
	now   func() time.Time
}

// NewEvaluator constructs an Evaluator. A missing store is rejected because
// rules must fail closed when effective-dated knowledge is unavailable.
func NewEvaluator(store RulesStore) (*Service, error) {
	if store == nil {
		return nil, ErrStoreNotConfigured
	}
	return &Service{store: store, now: time.Now}, nil
}

// Evaluate selects the effective rule, pins its version and knowledge release,
// and returns the explicit rule outcome for the derived event.
func (s *Service) Evaluate(ctx context.Context, event contracts.DerivedFinancialEvent) (Evaluation, error) {
	if s == nil || s.store == nil {
		return Evaluation{}, ErrStoreNotConfigured
	}
	if err := validateEventForEvaluation(event); err != nil {
		return Evaluation{}, err
	}
	companyID, err := uuid.Parse(strings.TrimSpace(event.CompanyID))
	if err != nil {
		return Evaluation{}, fmt.Errorf("%w: company_id: %v", ErrInvalidEvent, err)
	}
	scope := Scope{TenantID: strings.TrimSpace(event.TenantID), CompanyID: companyID}
	eventCode := strings.TrimSpace(event.FinancialEventCode)
	var rule Rule
	if event.RuleID != "" && event.RuleVersion != "" {
		if pinned, ok := s.store.(PinnedRuleStore); ok {
			rule, err = pinned.PinnedRule(ctx, scope, eventCode, event.RuleID, event.RuleVersion, event.EffectiveAt)
		} else {
			rule, err = s.store.EffectiveRule(ctx, scope, eventCode, event.EffectiveAt)
			if err == nil && (rule.RuleID != event.RuleID || rule.Version != event.RuleVersion) {
				err = fmt.Errorf("%w: selected rule differs from persisted derivation evidence", ErrInvalidRule)
			}
		}
	} else {
		rule, err = s.store.EffectiveRule(ctx, scope, eventCode, event.EffectiveAt)
	}
	if err != nil {
		return Evaluation{}, err
	}
	if err := rule.Validate(); err != nil {
		return Evaluation{}, fmt.Errorf("%w: %w", ErrInvalidRule, err)
	}
	if !rule.AppliesTo(scope) {
		return Evaluation{}, fmt.Errorf("%w: selected rule scope %s does not apply to the event", ErrInvalidRule, rule.ScopeType)
	}
	if rule.EventCode != strings.TrimSpace(event.FinancialEventCode) {
		return Evaluation{}, fmt.Errorf("%w: selected rule event code %q does not match %q", ErrInvalidRule, rule.EventCode, event.FinancialEventCode)
	}
	if event.RuleID != "" && (rule.RuleID != event.RuleID || rule.Version != event.RuleVersion) {
		return Evaluation{}, fmt.Errorf("%w: selected rule does not match persisted derivation rule %s/%s", ErrInvalidRule, event.RuleID, event.RuleVersion)
	}
	if !rule.IsEffectiveAt(event.EffectiveAt) {
		return Evaluation{}, fmt.Errorf("%w: selected rule is not effective at %s", ErrInvalidRule, event.EffectiveAt.UTC().Format(time.RFC3339Nano))
	}
	release, err := s.releaseFor(ctx, event, rule)
	if err != nil {
		return Evaluation{}, err
	}
	outcome, err := decide(rule, event)
	if err != nil {
		return Evaluation{}, err
	}
	evaluation := Evaluation{
		Outcome:                  outcome,
		ReasonCode:               rule.ReasonCode,
		RuleID:                   rule.RuleID,
		RuleVersion:              rule.Version,
		KnowledgeReleaseID:       release.ID.String(),
		EventDictionaryVersion:   release.EventDictionaryVersion,
		DataDictionaryVersion:    release.DataDictionaryVersion,
		FinancialRulesVersion:    release.FinancialRulesVersion,
		AccountingMappingVersion: release.AccountingMappingVersion,
		ContractSchemaVersion:    release.ContractSchemaVersion,
		RecognitionBasis:         rule.RecognitionBasis,
		MeasurementBasis:         rule.MeasurementBasis,
		ReversalPolicy:           rule.ReversalPolicy,
	}
	switch outcome {
	case OutcomeEligible, OutcomeDeferred:
		if err := event.Amount.ValidatePrecision(); err != nil {
			return Evaluation{}, fmt.Errorf("%w: measured amount: %v", ErrInvalidEvent, err)
		}
		evaluation.MeasuredAmount = event.Amount
	case OutcomeNotApplicable:
		decision, err := s.noImpactDecision(event, rule, release)
		if err != nil {
			return Evaluation{}, err
		}
		evaluation.Decision = &decision
	default:
		return Evaluation{}, fmt.Errorf("%w: %q", ErrInvalidRule, outcome)
	}
	return evaluation, nil
}

// SaveNoImpactDecision validates and persists the parent-level
// NO_FINANCIAL_IMPACT decision carried by a NOT_APPLICABLE evaluation. Callers
// must only invoke it after proving that every derived event for the parent is
// NOT_APPLICABLE; a parent with any ELIGIBLE or DEFERRED derived event must not
// adopt NO_FINANCIAL_IMPACT. Persist this decision before transitioning the
// parent event state.
func (s *Service) SaveNoImpactDecision(ctx context.Context, evaluation Evaluation) (contracts.DerivationDecision, error) {
	if s == nil || s.store == nil {
		return contracts.DerivationDecision{}, ErrStoreNotConfigured
	}
	decision, err := evaluation.NoImpactDecision()
	if err != nil {
		return contracts.DerivationDecision{}, err
	}
	if err := s.store.SaveDecision(ctx, decision); err != nil {
		return contracts.DerivationDecision{}, err
	}
	return decision, nil
}

func validateEventForEvaluation(event contracts.DerivedFinancialEvent) error {
	required := map[string]string{
		"parent_event_id":        event.ParentEventID,
		"parent_idempotency_key": event.ParentIdempotencyKey,
		"tenant_id":              event.TenantID,
		"company_id":             event.CompanyID,
		"financial_event_code":   event.FinancialEventCode,
	}
	for field, value := range required {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%w: %s is required", ErrInvalidEvent, field)
		}
	}
	if event.EffectiveAt.IsZero() {
		return fmt.Errorf("%w: effective_at is required", ErrInvalidEvent)
	}
	return nil
}
