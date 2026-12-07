package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/shopspring/decimal"
)

// eligibilityPredicate is the deterministic JSON form stored in
// ufis_financial_rules.eligibility_predicate.
//
// The accepted shape is:
//
//	{
//	  "all": [
//	    {"field": "amount", "operator": "gt", "value": "0"},
//	    {"field": "business_discriminator", "operator": "eq", "value": "NET"}
//	  ],
//	  "on_match": "ELIGIBLE",
//	  "on_miss": "DEFERRED"
//	}
//
// An empty object (or null) means the predicate always matches, so the rule
// outcome alone decides the result. on_match defaults to ELIGIBLE for
// SINGLE/MULTIPLE outcomes and NOT_APPLICABLE for NO_FINANCIAL_IMPACT outcomes.
// on_miss defaults to NOT_APPLICABLE.
type eligibilityPredicate struct {
	All     []predicateCondition `json:"all,omitempty"`
	OnMatch Outcome              `json:"on_match,omitempty"`
	OnMiss  Outcome              `json:"on_miss,omitempty"`
}

type predicateCondition struct {
	Field    string          `json:"field"`
	Operator string          `json:"operator"`
	Value    json.RawMessage `json:"value"`
}

func parsePredicate(raw json.RawMessage) (eligibilityPredicate, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return eligibilityPredicate{}, nil
	}
	var predicate eligibilityPredicate
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&predicate); err != nil {
		return eligibilityPredicate{}, fmt.Errorf("%w: %v", ErrInvalidPredicate, err)
	}
	if err := predicate.validate(); err != nil {
		return eligibilityPredicate{}, err
	}
	return predicate, nil
}

func (p eligibilityPredicate) validate() error {
	if p.OnMatch != "" && !p.OnMatch.Valid() {
		return fmt.Errorf("%w: on_match %q", ErrInvalidPredicate, p.OnMatch)
	}
	if p.OnMiss != "" && !p.OnMiss.Valid() {
		return fmt.Errorf("%w: on_miss %q", ErrInvalidPredicate, p.OnMiss)
	}
	for index, condition := range p.All {
		if strings.TrimSpace(condition.Field) == "" {
			return fmt.Errorf("%w: condition %d field is required", ErrInvalidPredicate, index)
		}
		if !supportedField(condition.Field) {
			return fmt.Errorf("%w: condition %d field %q", ErrInvalidPredicate, index, condition.Field)
		}
		if strings.TrimSpace(condition.Operator) == "" {
			return fmt.Errorf("%w: condition %d operator is required", ErrInvalidPredicate, index)
		}
		if !supportedOperator(condition.Operator) {
			return fmt.Errorf("%w: condition %d operator %q", ErrInvalidPredicate, index, condition.Operator)
		}
		if len(bytes.TrimSpace(condition.Value)) == 0 {
			return fmt.Errorf("%w: condition %d value is required", ErrInvalidPredicate, index)
		}
	}
	return nil
}

// supportedField returns whether a predicate may read the supplied derived event
// field. The list intentionally excludes accounting identifiers: rules decide
// eligibility and measurement only, while mapping owns accounts.
func supportedField(field string) bool {
	switch field {
	case "amount", "derived_seq",
		"derived_event_id", "parent_event_id", "parent_idempotency_key", "sub_idempotency_key",
		"tenant_id", "company_id", "ledger_id", "source_system", "financial_event_code",
		"source_line_key", "semantic_target_key", "business_discriminator",
		"rule_id", "rule_version", "knowledge_release_id", "currency":
		return true
	default:
		return false
	}
}

func supportedOperator(operator string) bool {
	switch operator {
	case "eq", "ne", "gt", "gte", "lt", "lte", "in", "not_in":
		return true
	default:
		return false
	}
}

func decide(rule Rule, event contracts.DerivedFinancialEvent) (Outcome, error) {
	predicate, err := parsePredicate(rule.EligibilityPredicate)
	if err != nil {
		return "", err
	}
	matched, err := predicate.matches(event)
	if err != nil {
		return "", err
	}
	defaultOutcome, err := outcomeFromRule(rule.Outcome)
	if err != nil {
		return "", err
	}
	selected := defaultOutcome
	if matched {
		if predicate.OnMatch != "" {
			selected = predicate.OnMatch
		}
	} else {
		selected = OutcomeNotApplicable
		if predicate.OnMiss != "" {
			selected = predicate.OnMiss
		}
	}
	if !selected.Valid() {
		return "", fmt.Errorf("%w: %q", ErrInvalidPredicate, selected)
	}
	if rule.Outcome == contracts.DerivationOutcomeNoImpact && selected != OutcomeNotApplicable {
		return "", fmt.Errorf("%w: NO_FINANCIAL_IMPACT rule cannot select %s", ErrInvalidPredicate, selected)
	}
	return selected, nil
}

func outcomeFromRule(outcome contracts.DerivationOutcome) (Outcome, error) {
	switch outcome {
	case contracts.DerivationOutcomeNoImpact:
		return OutcomeNotApplicable, nil
	case contracts.DerivationOutcomeSingle, contracts.DerivationOutcomeMultiple:
		return OutcomeEligible, nil
	default:
		return "", fmt.Errorf("%w: outcome %q", ErrInvalidRule, outcome)
	}
}

func (p eligibilityPredicate) matches(event contracts.DerivedFinancialEvent) (bool, error) {
	for _, condition := range p.All {
		matched, err := condition.matches(event)
		if err != nil {
			return false, err
		}
		if !matched {
			return false, nil
		}
	}
	return true, nil
}

func (c predicateCondition) matches(event contracts.DerivedFinancialEvent) (bool, error) {
	switch c.Field {
	case "amount":
		return matchDecimal(c, event.Amount.Amount())
	case "derived_seq":
		return matchDecimal(c, decimal.NewFromInt(int64(event.DerivedSeq)))
	default:
		actual, ok := stringField(event, c.Field)
		if !ok {
			return false, fmt.Errorf("%w: unknown field %q", ErrInvalidPredicate, c.Field)
		}
		return matchString(c, actual)
	}
}

func stringField(event contracts.DerivedFinancialEvent, field string) (string, bool) {
	switch field {
	case "derived_event_id":
		return event.DerivedEventID, true
	case "parent_event_id":
		return event.ParentEventID, true
	case "parent_idempotency_key":
		return event.ParentIdempotencyKey, true
	case "sub_idempotency_key":
		return event.SubIdempotencyKey, true
	case "tenant_id":
		return event.TenantID, true
	case "company_id":
		return event.CompanyID, true
	case "ledger_id":
		return event.LedgerID, true
	case "source_system":
		return event.SourceSystem, true
	case "financial_event_code":
		return event.FinancialEventCode, true
	case "source_line_key":
		return event.SourceLineKey, true
	case "semantic_target_key":
		return event.SemanticTargetKey, true
	case "business_discriminator":
		return event.BusinessDiscriminator, true
	case "rule_id":
		return event.RuleID, true
	case "rule_version":
		return event.RuleVersion, true
	case "knowledge_release_id":
		return event.KnowledgeReleaseID, true
	case "currency":
		return event.Currency, true
	default:
		return "", false
	}
}

func matchDecimal(condition predicateCondition, actual decimal.Decimal) (bool, error) {
	switch condition.Operator {
	case "in", "not_in":
		values, err := decimalArray(condition.Value)
		if err != nil {
			return false, err
		}
		found := false
		for _, value := range values {
			if actual.Equal(value) {
				found = true
				break
			}
		}
		if condition.Operator == "not_in" {
			return !found, nil
		}
		return found, nil
	default:
		expected, err := decimalValue(condition.Value)
		if err != nil {
			return false, err
		}
		return compareDecimal(actual, expected, condition.Operator)
	}
}

func matchString(condition predicateCondition, actual string) (bool, error) {
	switch condition.Operator {
	case "in", "not_in":
		values, err := stringArray(condition.Value)
		if err != nil {
			return false, err
		}
		found := false
		for _, value := range values {
			if actual == value {
				found = true
				break
			}
		}
		if condition.Operator == "not_in" {
			return !found, nil
		}
		return found, nil
	default:
		expected, err := stringValue(condition.Value)
		if err != nil {
			return false, err
		}
		return compareString(actual, expected, condition.Operator)
	}
}

func compareDecimal(actual, expected decimal.Decimal, operator string) (bool, error) {
	switch operator {
	case "eq":
		return actual.Equal(expected), nil
	case "ne":
		return !actual.Equal(expected), nil
	case "gt":
		return actual.GreaterThan(expected), nil
	case "gte":
		return actual.GreaterThanOrEqual(expected), nil
	case "lt":
		return actual.LessThan(expected), nil
	case "lte":
		return actual.LessThanOrEqual(expected), nil
	default:
		return false, fmt.Errorf("%w: operator %q", ErrInvalidPredicate, operator)
	}
}

func compareString(actual, expected, operator string) (bool, error) {
	switch operator {
	case "eq":
		return actual == expected, nil
	case "ne":
		return actual != expected, nil
	case "gt":
		return actual > expected, nil
	case "gte":
		return actual >= expected, nil
	case "lt":
		return actual < expected, nil
	case "lte":
		return actual <= expected, nil
	default:
		return false, fmt.Errorf("%w: operator %q", ErrInvalidPredicate, operator)
	}
}

func decimalValue(raw json.RawMessage) (decimal.Decimal, error) {
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		value, err := decimal.NewFromString(text)
		if err != nil {
			return decimal.Zero, fmt.Errorf("%w: amount value: %v", ErrInvalidPredicate, err)
		}
		return value, nil
	}
	var number json.Number
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&number); err != nil {
		return decimal.Zero, fmt.Errorf("%w: amount value: %v", ErrInvalidPredicate, err)
	}
	value, err := decimal.NewFromString(number.String())
	if err != nil {
		return decimal.Zero, fmt.Errorf("%w: amount value: %v", ErrInvalidPredicate, err)
	}
	return value, nil
}

func decimalArray(raw json.RawMessage) ([]decimal.Decimal, error) {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("%w: amount list: %v", ErrInvalidPredicate, err)
	}
	values := make([]decimal.Decimal, 0, len(items))
	for _, item := range items {
		value, err := decimalValue(item)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, nil
}

func stringValue(raw json.RawMessage) (string, error) {
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", fmt.Errorf("%w: string value: %v", ErrInvalidPredicate, err)
	}
	return value, nil
}

func stringArray(raw json.RawMessage) ([]string, error) {
	var values []string
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil, fmt.Errorf("%w: string list: %v", ErrInvalidPredicate, err)
	}
	return values, nil
}
