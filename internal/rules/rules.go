package rules

import (
	"context"
	"encoding/json"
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

// KnowledgeRelease pins the five dictionary versions that govern an event.
type KnowledgeRelease struct {
	ID          uuid.UUID
	ReleaseCode string

	EventDictionaryVersion   string
	DataDictionaryVersion    string
	FinancialRulesVersion    string
	AccountingMappingVersion string
	ContractSchemaVersion    string

	ScopeType ScopeType
	TenantID  string
	CompanyID uuid.UUID

	EffectiveFrom time.Time
	EffectiveTo   *time.Time
	IsActive      bool
}

// Validate checks that the release can supply every pinned version.
func (r KnowledgeRelease) Validate() error {
	if r.ID == uuid.Nil {
		return fmt.Errorf("%w: id is required", ErrInvalidKnowledgeRelease)
	}
	required := map[string]string{
		"release_code":               r.ReleaseCode,
		"event_dictionary_version":   r.EventDictionaryVersion,
		"data_dictionary_version":    r.DataDictionaryVersion,
		"financial_rules_version":    r.FinancialRulesVersion,
		"accounting_mapping_version": r.AccountingMappingVersion,
		"contract_schema_version":    r.ContractSchemaVersion,
	}
	for field, value := range required {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%w: %s is required", ErrInvalidKnowledgeRelease, field)
		}
	}
	if !r.ScopeType.Valid() {
		return fmt.Errorf("%w: scope type %q", ErrInvalidKnowledgeRelease, r.ScopeType)
	}
	switch r.ScopeType {
	case ScopeGlobal:
		if r.TenantID != "" || r.CompanyID != uuid.Nil {
			return fmt.Errorf("%w: GLOBAL release must not carry tenant or company", ErrInvalidKnowledgeRelease)
		}
	case ScopeTenant:
		if r.TenantID == "" || r.CompanyID != uuid.Nil {
			return fmt.Errorf("%w: TENANT release requires tenant only", ErrInvalidKnowledgeRelease)
		}
	case ScopeCompany:
		if r.TenantID == "" || r.CompanyID == uuid.Nil {
			return fmt.Errorf("%w: COMPANY release requires tenant and company", ErrInvalidKnowledgeRelease)
		}
	}
	if r.EffectiveFrom.IsZero() {
		return fmt.Errorf("%w: effective_from is required", ErrInvalidKnowledgeRelease)
	}
	if r.EffectiveTo != nil && !r.EffectiveTo.After(r.EffectiveFrom) {
		return fmt.Errorf("%w: effective_to must be after effective_from", ErrInvalidKnowledgeRelease)
	}
	return nil
}

// AppliesTo reports whether the release scope covers the supplied event.
func (r KnowledgeRelease) AppliesTo(scope Scope) bool {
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

func (s *Service) releaseFor(ctx context.Context, event contracts.DerivedFinancialEvent, rule Rule) (KnowledgeRelease, error) {
	releaseID := rule.KnowledgeReleaseID
	if releaseID == uuid.Nil {
		if strings.TrimSpace(event.KnowledgeReleaseID) == "" {
			return KnowledgeRelease{}, fmt.Errorf("%w: neither rule nor event pins a knowledge release", ErrInvalidKnowledgeRelease)
		}
		parsed, err := uuid.Parse(strings.TrimSpace(event.KnowledgeReleaseID))
		if err != nil {
			return KnowledgeRelease{}, fmt.Errorf("%w: event knowledge release: %v", ErrInvalidKnowledgeRelease, err)
		}
		releaseID = parsed
	}
	release, err := s.store.KnowledgeRelease(ctx, releaseID)
	if err != nil {
		return KnowledgeRelease{}, err
	}
	if err := release.Validate(); err != nil {
		return KnowledgeRelease{}, fmt.Errorf("%w: %v", ErrInvalidKnowledgeRelease, err)
	}
	if release.ID != releaseID {
		return KnowledgeRelease{}, fmt.Errorf("%w: returned release %s does not match requested %s", ErrInvalidKnowledgeRelease, release.ID, releaseID)
	}
	if strings.TrimSpace(event.KnowledgeReleaseID) != "" && strings.TrimSpace(event.KnowledgeReleaseID) != release.ID.String() {
		return KnowledgeRelease{}, fmt.Errorf("%w: event pins release %s but rule selects %s", ErrInvalidKnowledgeRelease, event.KnowledgeReleaseID, release.ID)
	}
	companyID, err := uuid.Parse(strings.TrimSpace(event.CompanyID))
	if err != nil {
		return KnowledgeRelease{}, fmt.Errorf("%w: company_id: %v", ErrInvalidKnowledgeRelease, err)
	}
	if !release.AppliesTo(Scope{TenantID: event.TenantID, CompanyID: companyID}) {
		return KnowledgeRelease{}, fmt.Errorf("%w: release %s scope does not apply to the event", ErrInvalidKnowledgeRelease, release.ID)
	}
	if release.EffectiveFrom.After(event.EffectiveAt) ||
		(release.EffectiveTo != nil && !event.EffectiveAt.Before(*release.EffectiveTo)) {
		return KnowledgeRelease{}, fmt.Errorf("%w: release %s is not effective at %s", ErrInvalidKnowledgeRelease, release.ID, event.EffectiveAt.UTC().Format(time.RFC3339Nano))
	}
	return release, nil
}

func (s *Service) noImpactDecision(event contracts.DerivedFinancialEvent, rule Rule, release KnowledgeRelease) (contracts.DerivationDecision, error) {
	decidedAt := time.Now().UTC()
	if s.now != nil {
		decidedAt = s.now().UTC()
	}
	decision := contracts.DerivationDecision{
		ID:                     decisionID(event.ParentEventID, "", rule.RuleID, rule.Version, release.ID.String(), string(contracts.DerivationOutcomeNoImpact)),
		ParentEventID:          event.ParentEventID,
		ParentIdempotencyKey:   event.ParentIdempotencyKey,
		SubIdempotencyKey:      "",
		Outcome:                contracts.DerivationOutcomeNoImpact,
		DerivedCount:           0,
		RuleID:                 rule.RuleID,
		RuleVersion:            rule.Version,
		ReasonCode:             rule.ReasonCode,
		KnowledgeReleaseID:     release.ID.String(),
		EventDictionaryVersion: release.EventDictionaryVersion,
		DataDictionaryVersion:  release.DataDictionaryVersion,
		ContractSchemaVersion:  release.ContractSchemaVersion,
		DecidedAt:              decidedAt,
	}
	if err := decision.Validate(); err != nil {
		return contracts.DerivationDecision{}, fmt.Errorf("%w: %v", ErrInvalidDecision, err)
	}
	return decision, nil
}

// decisionID derives a stable identifier from the decision's evidence so replay
// cannot create a second row for the same parent and semantic sub-key.
func decisionID(parentEventID, subKey, ruleID, ruleVersion, releaseID, outcome string) string {
	payload := strings.Join([]string{
		"ufis-derivation-decision-v1",
		parentEventID,
		subKey,
		ruleID,
		ruleVersion,
		releaseID,
		outcome,
	}, "\x00")
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(payload)).String()
}
