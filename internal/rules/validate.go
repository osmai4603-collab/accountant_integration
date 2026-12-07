package rules

import (
	"encoding/json"
	"fmt"

	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
)

// ValidateEligibilityPredicate validates a raw eligibility predicate with the
// exact parser used during rule evaluation. The predicate must be valid JSON,
// contain only known keys and fields, and use supported operators. Accounting
// identifiers are not valid predicate fields: rules own eligibility, while
// mapping owns accounts.
func ValidateEligibilityPredicate(raw json.RawMessage) error {
	_, err := parsePredicate(raw)
	return err
}

// ValidateRuleDefinition validates a complete rule definition before it is
// persisted. It applies the same rule and predicate constraints used at
// evaluation time, so a definition accepted by the administrative gateway can
// be evaluated deterministically by the worker.
func ValidateRuleDefinition(rule Rule) error {
	if err := rule.Validate(); err != nil {
		return err
	}
	predicate, err := parsePredicate(rule.EligibilityPredicate)
	if err != nil {
		return err
	}
	if rule.Outcome == contracts.DerivationOutcomeNoImpact {
		if predicate.OnMatch != "" && predicate.OnMatch != OutcomeNotApplicable {
			return fmt.Errorf("%w: NO_FINANCIAL_IMPACT rule cannot select %s on match",
				ErrInvalidPredicate, predicate.OnMatch)
		}
		if predicate.OnMiss != "" && predicate.OnMiss != OutcomeNotApplicable {
			return fmt.Errorf("%w: NO_FINANCIAL_IMPACT rule cannot select %s on miss",
				ErrInvalidPredicate, predicate.OnMiss)
		}
	}
	return nil
}
