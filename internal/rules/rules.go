package rules

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
)

var (
	// ErrRuleNotFound means no effective rule exists for the requested scope,
	// event code, and EffectiveAt. Rules fail closed: callers must not invent a
	// default decision when a rule is missing.
	ErrRuleNotFound = errors.New("rules: no effective rule configured")
	// ErrAmbiguousRule means more than one rule with the same scope precedence is
	// effective at the requested instant. Overlapping windows are a configuration
	// defect and must fail closed rather than choosing arbitrarily.
	ErrAmbiguousRule = errors.New("rules: ambiguous effective rule")
	// ErrInvalidRule means an effective rule row cannot be evaluated safely.
	ErrInvalidRule = errors.New("rules: invalid effective rule")
	// ErrInvalidPredicate means an eligibility predicate is malformed or cannot
	// be evaluated deterministically.
	ErrInvalidPredicate = errors.New("rules: invalid eligibility predicate")
	// ErrKnowledgeReleaseNotFound means the rule's pinned knowledge release does
	// not exist.
	ErrKnowledgeReleaseNotFound = errors.New("rules: knowledge release not found")
	// ErrInvalidKnowledgeRelease means the knowledge release cannot prove the
	// five dictionary versions required for a decision.
	ErrInvalidKnowledgeRelease = errors.New("rules: invalid knowledge release")
	// ErrUnsupportedMeasurementBasis means a configured basis has no deterministic
	// measurement implementation in this integration layer.
	ErrUnsupportedMeasurementBasis = errors.New("rules: unsupported measurement basis")
	// ErrInvalidEvent means a derived event lacks fields needed for rule
	// evaluation.
	ErrInvalidEvent = errors.New("rules: invalid derived financial event")
	// ErrDecisionRequired means a NOT_APPLICABLE outcome was adopted without the
	// mandatory documented DerivationDecision.
	ErrDecisionRequired = errors.New("rules: no-financial-impact decision is required")
	// ErrInvalidDecision means a produced or supplied decision does not satisfy
	// the contracts evidence rules.
	ErrInvalidDecision = errors.New("rules: invalid derivation decision")
	// ErrDecisionConflict means an existing decision for the same parent and
	// semantic sub-key carries different evidence. Decisions are not rewritten.
	ErrDecisionConflict = errors.New("rules: derivation decision evidence conflict")
	// ErrStoreNotConfigured means the evaluator has no RulesStore.
	ErrStoreNotConfigured = errors.New("rules: rules store is not configured")
)

// ScopeType mirrors the effective-dated scope precedence in the dictionaries
// specification: COMPANY > TENANT > GLOBAL.
type ScopeType string

const (
	ScopeGlobal  ScopeType = "GLOBAL"
	ScopeTenant  ScopeType = "TENANT"
	ScopeCompany ScopeType = "COMPANY"
)

// Valid reports whether the scope is one of the published values.
func (s ScopeType) Valid() bool {
	switch s {
	case ScopeGlobal, ScopeTenant, ScopeCompany:
		return true
	default:
		return false
	}
}

// Precedence returns the lookup priority for a scope. Higher values win.
func (s ScopeType) Precedence() int {
	switch s {
	case ScopeCompany:
		return 3
	case ScopeTenant:
		return 2
	case ScopeGlobal:
		return 1
	default:
		return 0
	}
}

// ReversalPolicy mirrors the rule-level reversal/compensation policy. Rules own
// this value; mapping only reads it.
type ReversalPolicy string

const (
	ReversalCompensate ReversalPolicy = "COMPENSATE"
	ReversalReverse    ReversalPolicy = "REVERSE"
	ReversalNone       ReversalPolicy = "NONE"
)

// Valid reports whether the reversal policy is one of the published values.
func (p ReversalPolicy) Valid() bool {
	switch p {
	case ReversalCompensate, ReversalReverse, ReversalNone:
		return true
	default:
		return false
	}
}

// Scope identifies the tenant/company context used for effective-dated rule
// selection. A zero CompanyID restricts lookup to GLOBAL and TENANT rules.
type Scope struct {
	TenantID  string
	CompanyID uuid.UUID
}

// Validate checks the minimum fields needed to query effective-dated rules.
func (s Scope) Validate() error {
	if strings.TrimSpace(s.TenantID) == "" {
		return fmt.Errorf("%w: tenant_id is required", ErrInvalidRule)
	}
	return nil
}

// RulesStore supplies effective-dated rules and releases and persists decisions.
// The interface is intentionally read-only for rule evaluation and append-only
// for decisions.
type RulesStore interface {
	EffectiveRule(ctx context.Context, scope Scope, eventCode string, effectiveAt time.Time) (Rule, error)
	KnowledgeRelease(ctx context.Context, id uuid.UUID) (KnowledgeRelease, error)
	SaveDecision(ctx context.Context, decision contracts.DerivationDecision) error
}

// PinnedRuleStore resolves the exact rule/version carried by persisted
// derivation evidence. It supports replay after a newer rule becomes active.
type PinnedRuleStore interface {
	PinnedRule(ctx context.Context, scope Scope, eventCode, ruleID, ruleVersion string, effectiveAt time.Time) (Rule, error)
}

// Evaluator inspects one derived financial event against the rule effective at
// the event's EffectiveAt and returns an explicit ELIGIBLE/DEFERRED/
// NOT_APPLICABLE decision.
type Evaluator interface {
	Evaluate(ctx context.Context, event contracts.DerivedFinancialEvent) (Evaluation, error)
}
