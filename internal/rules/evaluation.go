package rules

import (
	"fmt"

	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
)

// Outcome is the explicit rule-level result for one derived financial event.
type Outcome string

const (
	// OutcomeEligible means the event is eligible for posting with the measured
	// amount.
	OutcomeEligible Outcome = "ELIGIBLE"
	// OutcomeDeferred means the event is recognised but must not be posted yet.
	OutcomeDeferred Outcome = "DEFERRED"
	// OutcomeNotApplicable means the event has no financial impact and therefore
	// needs documented NO_FINANCIAL_IMPACT evidence.
	OutcomeNotApplicable Outcome = "NOT_APPLICABLE"
)

// Valid reports whether the outcome belongs to the published rule decision set.
func (o Outcome) Valid() bool {
	switch o {
	case OutcomeEligible, OutcomeDeferred, OutcomeNotApplicable:
		return true
	default:
		return false
	}
}

// Evaluation is the rule decision returned for one derived event. Rule and
// release fields are pinned from the effective-dated store, never inferred by
// downstream mapping.
type Evaluation struct {
	Outcome    Outcome
	ReasonCode string

	RuleID      string
	RuleVersion string

	KnowledgeReleaseID       string
	EventDictionaryVersion   string
	DataDictionaryVersion    string
	FinancialRulesVersion    string
	AccountingMappingVersion string
	ContractSchemaVersion    string

	RecognitionBasis string
	MeasurementBasis string
	ReversalPolicy   ReversalPolicy

	// MeasuredAmount is populated for ELIGIBLE and DEFERRED outcomes. It is the
	// exact amount supplied by the derived event after precision validation.
	MeasuredAmount contracts.Money

	// Decision is populated only for NOT_APPLICABLE. It is parent-level
	// NO_FINANCIAL_IMPACT evidence: zero derived count and an empty semantic
	// sub-key, as required by contracts.DerivationDecision.Validate.
	Decision *contracts.DerivationDecision
}

// NoImpactDecision returns the validated parent-level decision that must be
// persisted before the parent event can adopt NO_FINANCIAL_IMPACT.
func (e Evaluation) NoImpactDecision() (contracts.DerivationDecision, error) {
	if e.Outcome != OutcomeNotApplicable {
		return contracts.DerivationDecision{}, fmt.Errorf("%w: outcome %q does not require no-impact evidence", ErrInvalidDecision, e.Outcome)
	}
	if e.Decision == nil {
		return contracts.DerivationDecision{}, fmt.Errorf("%w: NOT_APPLICABLE requires a documented DerivationDecision", ErrDecisionRequired)
	}
	if err := e.Decision.Validate(); err != nil {
		return contracts.DerivationDecision{}, fmt.Errorf("%w: %v", ErrInvalidDecision, err)
	}
	return *e.Decision, nil
}
