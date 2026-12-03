package derivation

import (
	"fmt"
	"strings"

	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
)

// Validate proves that the result is internally consistent before it is used
// or persisted. It preserves contracts.ErrDerivationIdentityCollision when the
// events contain a duplicate semantic identity.
func (r DerivationResult) Validate() error {
	if err := r.Decision.Validate(); err != nil {
		return err
	}
	if r.Decision.DerivedCount != len(r.Events) {
		return fmt.Errorf("%w: decision count %d does not match %d derived events",
			ErrInvalidDerivationResult, r.Decision.DerivedCount, len(r.Events))
	}

	switch len(r.Events) {
	case 0:
		if r.Decision.Outcome != contracts.DerivationOutcomeNoImpact {
			return fmt.Errorf("%w: zero events require NO_FINANCIAL_IMPACT", ErrInvalidDerivationResult)
		}
		if r.Decision.SubIdempotencyKey != "" {
			return fmt.Errorf("%w: zero events must not carry a sub-idempotency key", ErrInvalidDerivationResult)
		}
		if len(r.SupportingDecisions) != 0 {
			return fmt.Errorf("%w: zero events must not carry supporting decisions", ErrInvalidDerivationResult)
		}
	case 1:
		if r.Decision.Outcome != contracts.DerivationOutcomeSingle {
			return fmt.Errorf("%w: one event requires SINGLE_DERIVATION", ErrInvalidDerivationResult)
		}
		if r.Decision.SubIdempotencyKey != r.Events[0].SubIdempotencyKey {
			return fmt.Errorf("%w: single decision key does not match the derived event", ErrInvalidDerivationResult)
		}
		if r.Events[0].DerivationDecisionID != r.Decision.ID {
			return fmt.Errorf("%w: single event must reference the primary decision", ErrInvalidDerivationResult)
		}
		if len(r.SupportingDecisions) != 0 {
			return fmt.Errorf("%w: single derivation must not carry supporting decisions", ErrInvalidDerivationResult)
		}
	default:
		if r.Decision.Outcome != contracts.DerivationOutcomeMultiple {
			return fmt.Errorf("%w: multiple events require MULTIPLE_DERIVATIONS", ErrInvalidDerivationResult)
		}
		if r.Decision.SubIdempotencyKey != "" {
			return fmt.Errorf("%w: a parent-level multiple decision must not carry a sub-idempotency key", ErrInvalidDerivationResult)
		}
		if len(r.SupportingDecisions) != len(r.Events) {
			return fmt.Errorf("%w: multiple derivation requires one supporting decision per event", ErrInvalidDerivationResult)
		}
	}

	decisions := make(map[string]contracts.DerivationDecision, 1+len(r.SupportingDecisions))
	keys := make(map[string]struct{}, 1+len(r.SupportingDecisions))
	addDecision := func(decision contracts.DerivationDecision, primary bool) error {
		if err := decision.Validate(); err != nil {
			return err
		}
		if decision.ParentEventID != r.Decision.ParentEventID || decision.ParentIdempotencyKey != r.Decision.ParentIdempotencyKey {
			return fmt.Errorf("%w: decision %s belongs to a different parent", ErrInvalidDerivationResult, decision.ID)
		}
		if _, exists := decisions[decision.ID]; exists {
			return fmt.Errorf("%w: duplicate decision id %s", ErrInvalidDerivationResult, decision.ID)
		}
		key := decision.ParentEventID + "\x00" + decision.SubIdempotencyKey
		if _, exists := keys[key]; exists {
			return fmt.Errorf("%w: duplicate decision identity for %s", ErrInvalidDerivationResult, decision.ID)
		}
		decisions[decision.ID] = decision
		keys[key] = struct{}{}
		if !primary && decision.SubIdempotencyKey == "" {
			return fmt.Errorf("%w: supporting decision %s must carry a sub-idempotency key", ErrInvalidDerivationResult, decision.ID)
		}
		return nil
	}
	if err := addDecision(r.Decision, true); err != nil {
		return err
	}

	eventsByKey := make(map[string]contracts.DerivedFinancialEvent, len(r.Events))
	for _, event := range r.Events {
		if event.ParentEventID != r.Decision.ParentEventID || event.ParentIdempotencyKey != r.Decision.ParentIdempotencyKey {
			return fmt.Errorf("%w: derived event %s belongs to a different parent", ErrInvalidDerivationResult, event.DerivedEventID)
		}
		key := event.ParentEventID + "\x00" + event.SubIdempotencyKey
		if _, exists := eventsByKey[key]; exists {
			return fmt.Errorf("%w: duplicate derived event identity", ErrInvalidDerivationResult)
		}
		eventsByKey[key] = event
	}
	for _, decision := range r.SupportingDecisions {
		if err := addDecision(decision, false); err != nil {
			return err
		}
		if _, exists := eventsByKey[decision.ParentEventID+"\x00"+decision.SubIdempotencyKey]; !exists {
			return fmt.Errorf("%w: supporting decision %s has no matching derived event", ErrInvalidDerivationResult, decision.ID)
		}
	}

	if err := contracts.ValidateDerivedIdentities(r.Events); err != nil {
		return err
	}
	for _, event := range r.Events {
		if err := event.Validate(); err != nil {
			return err
		}
		decision, exists := decisions[event.DerivationDecisionID]
		if !exists {
			return fmt.Errorf("%w: derived event %s references unknown decision %s",
				ErrInvalidDerivationResult, event.DerivedEventID, event.DerivationDecisionID)
		}
		if decision.ParentEventID != event.ParentEventID || decision.SubIdempotencyKey != event.SubIdempotencyKey {
			return fmt.Errorf("%w: derived event %s and decision %s have different semantic identities",
				ErrInvalidDerivationResult, event.DerivedEventID, decision.ID)
		}
		if decision.KnowledgeReleaseID != event.KnowledgeReleaseID ||
			decision.EventDictionaryVersion != event.EventDictionaryVersion ||
			decision.DataDictionaryVersion != event.DataDictionaryVersion ||
			decision.ContractSchemaVersion != event.ContractSchemaVersion {
			return fmt.Errorf("%w: derived event %s and decision %s pin different versions",
				ErrInvalidDerivationResult, event.DerivedEventID, decision.ID)
		}
		if strings.TrimSpace(event.RuleID) == "" || event.RuleID != decision.RuleID || event.RuleVersion != decision.RuleVersion {
			return fmt.Errorf("%w: derived event %s and decision %s pin different rules",
				ErrInvalidDerivationResult, event.DerivedEventID, decision.ID)
		}
	}
	return nil
}
