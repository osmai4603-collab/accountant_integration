package rules

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
)

func TestValidateRuleDefinitionMatchesEvaluationContract(t *testing.T) {
	rule := testRule(t, contracts.DerivationOutcomeSingle,
		`{"all":[{"field":"amount","operator":"gt","value":"0"}],"on_miss":"DEFERRED"}`, testRelease(t))
	if err := ValidateRuleDefinition(rule); err != nil {
		t.Fatalf("valid rule rejected: %v", err)
	}
}

func TestValidateEligibilityPredicateRejectsUnknownAndAccountingFields(t *testing.T) {
	cases := map[string]string{
		"unknown field":     `{"all":[{"field":"unknown_field","operator":"eq","value":"x"}]}`,
		"account field":     `{"all":[{"field":"account_id","operator":"eq","value":"x"}]}`,
		"gl account field":  `{"all":[{"field":"gl_account","operator":"eq","value":"x"}]}`,
		"ledger account":    `{"all":[{"field":"ledger_account","operator":"eq","value":"x"}]}`,
		"unknown top-level": `{"when":"always"}`,
		"unknown operator":  `{"all":[{"field":"amount","operator":"contains","value":"1"}]}`,
		"missing value":     `{"all":[{"field":"amount","operator":"eq"}]}`,
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if err := ValidateEligibilityPredicate(json.RawMessage(raw)); !errors.Is(err, ErrInvalidPredicate) {
				t.Fatalf("error = %v, want ErrInvalidPredicate", err)
			}
		})
	}
}

func TestValidateRuleDefinitionRejectsUnsupportedMeasurementBasis(t *testing.T) {
	rule := testRule(t, contracts.DerivationOutcomeSingle, `{}`, testRelease(t))
	rule.MeasurementBasis = "PERCENTAGE"
	if err := ValidateRuleDefinition(rule); !errors.Is(err, ErrUnsupportedMeasurementBasis) {
		t.Fatalf("error = %v, want ErrUnsupportedMeasurementBasis", err)
	}
}

func TestValidateRuleDefinitionRejectsNoImpactPredicateSelectingEligible(t *testing.T) {
	rule := testRule(t, contracts.DerivationOutcomeNoImpact,
		`{"all":[],"on_match":"ELIGIBLE"}`, testRelease(t))
	if err := ValidateRuleDefinition(rule); !errors.Is(err, ErrInvalidPredicate) {
		t.Fatalf("on_match error = %v, want ErrInvalidPredicate", err)
	}
	rule.EligibilityPredicate = json.RawMessage(`{"all":[],"on_miss":"DEFERRED"}`)
	if err := ValidateRuleDefinition(rule); !errors.Is(err, ErrInvalidPredicate) {
		t.Fatalf("on_miss error = %v, want ErrInvalidPredicate", err)
	}
}
