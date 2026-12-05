package rules

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
)

// Rule is the effective-dated financial rule snapshot selected for an event.
// It deliberately contains no accounting identifiers or journal templates.
type Rule struct {
	ID uuid.UUID

	RuleID  string
	Version string

	NameAr      string
	Description string

	EventCode string

	EligibilityPredicate json.RawMessage

	RecognitionBasis string
	MeasurementBasis string
	ReasonCode       string

	Outcome        contracts.DerivationOutcome
	ReversalPolicy ReversalPolicy

	ScopeType ScopeType
	TenantID  string
	CompanyID uuid.UUID

	KnowledgeReleaseID uuid.UUID

	EffectiveFrom time.Time
	EffectiveTo   *time.Time
	IsActive      bool
}

// IsEffectiveAt reports whether the rule applies at the supplied instant using
// the half-open window [EffectiveFrom, EffectiveTo).
func (r Rule) IsEffectiveAt(at time.Time) bool {
	return !at.IsZero() && !r.EffectiveFrom.IsZero() && !at.Before(r.EffectiveFrom) &&
		(r.EffectiveTo == nil || at.Before(*r.EffectiveTo))
}

// AppliesTo reports whether the rule's scope matches the requested lookup
// context. COMPANY rules require tenant and company; TENANT rules require
// tenant only; GLOBAL rules require neither.
func (r Rule) AppliesTo(scope Scope) bool {
	switch r.ScopeType {
	case ScopeCompany:
		return r.TenantID == scope.TenantID && scope.CompanyID != uuid.Nil && r.CompanyID == scope.CompanyID
	case ScopeTenant:
		return r.TenantID == scope.TenantID && r.CompanyID == uuid.Nil
	case ScopeGlobal:
		return r.TenantID == "" && r.CompanyID == uuid.Nil
	default:
		return false
	}
}

// Validate checks that an effective rule carries complete decision evidence.
func (r Rule) Validate() error {
	if r.ID == uuid.Nil {
		return fmt.Errorf("%w: id is required", ErrInvalidRule)
	}
	required := map[string]string{
		"rule_id":           r.RuleID,
		"version":           r.Version,
		"event_code":        r.EventCode,
		"recognition_basis": r.RecognitionBasis,
		"measurement_basis": r.MeasurementBasis,
		"reason_code":       r.ReasonCode,
	}
	for field, value := range required {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%w: %s is required", ErrInvalidRule, field)
		}
	}
	if !r.Outcome.Valid() {
		return fmt.Errorf("%w: outcome %q", ErrInvalidRule, r.Outcome)
	}
	if strings.TrimSpace(r.MeasurementBasis) != "TRANSACTION_AMOUNT" {
		return fmt.Errorf("%w: %q", ErrUnsupportedMeasurementBasis, r.MeasurementBasis)
	}
	if !r.ReversalPolicy.Valid() {
		return fmt.Errorf("%w: reversal policy %q", ErrInvalidRule, r.ReversalPolicy)
	}
	if !r.ScopeType.Valid() {
		return fmt.Errorf("%w: scope type %q", ErrInvalidRule, r.ScopeType)
	}
	switch r.ScopeType {
	case ScopeGlobal:
		if r.TenantID != "" || r.CompanyID != uuid.Nil {
			return fmt.Errorf("%w: GLOBAL rule must not carry tenant or company", ErrInvalidRule)
		}
	case ScopeTenant:
		if r.TenantID == "" || r.CompanyID != uuid.Nil {
			return fmt.Errorf("%w: TENANT rule requires tenant only", ErrInvalidRule)
		}
	case ScopeCompany:
		if r.TenantID == "" || r.CompanyID == uuid.Nil {
			return fmt.Errorf("%w: COMPANY rule requires tenant and company", ErrInvalidRule)
		}
	}
	if r.EffectiveFrom.IsZero() {
		return fmt.Errorf("%w: effective_from is required", ErrInvalidRule)
	}
	if r.EffectiveTo != nil && !r.EffectiveTo.After(r.EffectiveFrom) {
		return fmt.Errorf("%w: effective_to must be after effective_from", ErrInvalidRule)
	}
	if len(r.EligibilityPredicate) > 0 && !json.Valid(r.EligibilityPredicate) {
		return fmt.Errorf("%w: eligibility predicate is not valid JSON", ErrInvalidRule)
	}
	return nil
}
