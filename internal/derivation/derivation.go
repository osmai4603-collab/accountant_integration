// Package derivation materializes the deterministic 0/1/N financial events for
// one validated operational event.
//
// The package owns semantic identity and version pinning only. It deliberately
// contains no recognition, measurement, or accounting-mapping logic; callers
// supply the explicit derivative plan and the rule/knowledge-release context.
package derivation

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
)

var (
	// ErrInvalidDerivationInput indicates that the parent event or the explicit
	// derivation context is missing required lineage, rule, or version data.
	ErrInvalidDerivationInput = errors.New("derivation: invalid input")
	// ErrInvalidDerivationResult indicates that the generated result is
	// internally inconsistent (for example an event points at the wrong
	// decision or the primary decision has the wrong cardinality).
	ErrInvalidDerivationResult = errors.New("derivation: invalid result")
)

// KnowledgeRelease pins the five UFIS dictionary versions together. A
// KnowledgeReleaseID plus this bundle is the historical interpretation context
// for every derived event.
type KnowledgeRelease struct {
	ID                       string
	EventDictionaryVersion   string
	DataDictionaryVersion    string
	FinancialRulesVersion    string
	AccountingMappingVersion string
	ContractSchemaVersion    string
}

func (k KnowledgeRelease) validate() error {
	required := map[string]string{
		"knowledge_release_id":       k.ID,
		"event_dictionary_version":   k.EventDictionaryVersion,
		"data_dictionary_version":    k.DataDictionaryVersion,
		"financial_rules_version":    k.FinancialRulesVersion,
		"accounting_mapping_version": k.AccountingMappingVersion,
		"contract_schema_version":    k.ContractSchemaVersion,
	}
	for field, value := range required {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%w: %s is required", ErrInvalidDerivationInput, field)
		}
	}
	return nil
}

// RuleRef is the rule identity and reason that governs the derivation decision.
// The rule evaluator (P6-02) selects it; derivation only pins it on the output.
type RuleRef struct {
	ID         string
	Version    string
	ReasonCode string
}

func (r RuleRef) validate() error {
	required := map[string]string{
		"rule_id":      r.ID,
		"rule_version": r.Version,
		"reason_code":  r.ReasonCode,
	}
	for field, value := range required {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%w: %s is required", ErrInvalidDerivationInput, field)
		}
	}
	return nil
}

// DerivativeSpec is one planned financial event before semantic identity and
// version data are materialized. It is intentionally data-only so a rules
// engine can build it without importing accounting or mapping packages.
type DerivativeSpec struct {
	FinancialEventCode    string `json:"financial_event_code"`
	SourceLineKey         string `json:"source_line_key"`
	SemanticTargetKey     string `json:"semantic_target_key"`
	BusinessDiscriminator string `json:"business_discriminator,omitempty"`

	Amount contracts.Money `json:"amount"`

	// Optional overrides; when zero the parent envelope values are used.
	LedgerID     string `json:"ledger_id,omitempty"`
	SourceSystem string `json:"source_system,omitempty"`

	OccurredAt  time.Time `json:"occurred_at,omitempty"`
	EffectiveAt time.Time `json:"effective_at,omitempty"`

	PostingSetID  string                  `json:"posting_set_id,omitempty"`
	PostingPolicy contracts.PostingPolicy `json:"posting_policy,omitempty"`
	// PostingGroupKey separates ADQ-07 groups under one parent. When omitted,
	// the planner groups derivatives by posting policy for compatibility.
	PostingGroupKey string `json:"posting_group_key,omitempty"`
}

func (s DerivativeSpec) validate() error {
	required := map[string]string{
		"financial_event_code": s.FinancialEventCode,
		"source_line_key":      s.SourceLineKey,
		"semantic_target_key":  s.SemanticTargetKey,
	}
	for field, value := range required {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%w: %s is required", ErrInvalidDerivationInput, field)
		}
	}
	if err := s.Amount.ValidatePrecision(); err != nil {
		return fmt.Errorf("%w: amount: %v", ErrInvalidDerivationInput, err)
	}
	return nil
}

// DerivationInput is the explicit context required to derive one parent event:
// the governing rule, the pinned knowledge release, and the planned derivatives.
// An empty Derivatives slice is the documented zero-impact case.
type DerivationInput struct {
	Rule             RuleRef
	KnowledgeRelease KnowledgeRelease

	// DecidedAt is pinned on every decision. When zero, the parent event's
	// ReceivedAt is used; if that is also zero, the current UTC time is used.
	DecidedAt time.Time

	Derivatives []DerivativeSpec
}

// DerivationResult carries the parent-level decision, the derived events, and
// any per-event evidence decisions required by the persistence schema.
//
// Decision is always the parent-level outcome (NO_FINANCIAL_IMPACT,
// SINGLE_DERIVATION, or MULTIPLE_DERIVATIONS). For N derivations,
// SupportingDecisions holds one additional decision per derived event so each
// row in derived_financial_events can satisfy the schema's composite
// (parent_event_id, sub_idempotency_key) decision foreign key. Each derived
// event's DerivationDecisionID references a decision in this result.
type DerivationResult struct {
	Decision            contracts.DerivationDecision
	SupportingDecisions []contracts.DerivationDecision
	Events              []contracts.DerivedFinancialEvent
}

// AllDecisions returns the parent decision followed by the supporting
// per-event decisions.
func (r DerivationResult) AllDecisions() []contracts.DerivationDecision {
	decisions := make([]contracts.DerivationDecision, 0, 1+len(r.SupportingDecisions))
	decisions = append(decisions, r.Decision)
	decisions = append(decisions, r.SupportingDecisions...)
	return decisions
}

// Deriver turns an operational event and an explicit derivation context into a
// deterministic 0/1/N result.
type Deriver interface {
	Derive(ctx context.Context, event contracts.EconomicEvent, input DerivationInput) (DerivationResult, error)
}

// Service is the default Deriver. It is stateless and safe for concurrent use.
type Service struct{}

// NewService creates the default derivation service.
func NewService() *Service { return &Service{} }

var _ Deriver = (*Service)(nil)

// Derive materializes the semantic identities and pinned versions for every
// planned derivative. It fails closed on duplicate semantic identities rather
// than repairing them with DerivedSeq.
func (s *Service) Derive(ctx context.Context, event contracts.EconomicEvent, input DerivationInput) (DerivationResult, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return DerivationResult{}, err
		}
	}
	if err := validateParentEvent(event); err != nil {
		return DerivationResult{}, err
	}
	if err := input.Rule.validate(); err != nil {
		return DerivationResult{}, err
	}
	if err := input.KnowledgeRelease.validate(); err != nil {
		return DerivationResult{}, err
	}

	decidedAt := input.DecidedAt
	if decidedAt.IsZero() {
		decidedAt = event.Envelope.ReceivedAt
	}
	if decidedAt.IsZero() {
		return DerivationResult{}, fmt.Errorf("%w: decided_at or parent received_at is required for deterministic replay", ErrInvalidDerivationInput)
	}
	decidedAt = decidedAt.UTC()

	parentEventID := event.Envelope.EventID
	parentIdempotencyKey := event.Envelope.IdempotencyKey

	if len(input.Derivatives) == 0 {
		decision := contracts.DerivationDecision{
			ID:                     decisionID(parentEventID, ""),
			ParentEventID:          parentEventID,
			ParentIdempotencyKey:   parentIdempotencyKey,
			Outcome:                contracts.DerivationOutcomeNoImpact,
			DerivedCount:           0,
			RuleID:                 input.Rule.ID,
			RuleVersion:            input.Rule.Version,
			ReasonCode:             input.Rule.ReasonCode,
			KnowledgeReleaseID:     input.KnowledgeRelease.ID,
			EventDictionaryVersion: input.KnowledgeRelease.EventDictionaryVersion,
			DataDictionaryVersion:  input.KnowledgeRelease.DataDictionaryVersion,
			ContractSchemaVersion:  input.KnowledgeRelease.ContractSchemaVersion,
			DecidedAt:              decidedAt,
		}
		result := DerivationResult{Decision: decision}
		if err := result.Validate(); err != nil {
			return DerivationResult{}, err
		}
		return result, nil
	}

	// Canonicalize presentation order so the same semantic plan produces the
	// same event list and DerivedSeq values regardless of caller iteration order.
	derivatives := append([]DerivativeSpec(nil), input.Derivatives...)
	sort.SliceStable(derivatives, func(i, j int) bool {
		return lessDerivative(derivatives[i], derivatives[j])
	})

	events := make([]contracts.DerivedFinancialEvent, 0, len(derivatives))
	for seq, spec := range derivatives {
		derived, err := buildEvent(event, input, spec, seq)
		if err != nil {
			return DerivationResult{}, err
		}
		events = append(events, derived)
	}
	if err := contracts.ValidateDerivedIdentities(events); err != nil {
		return DerivationResult{}, err
	}

	outcome := contracts.DerivationOutcomeMultiple
	primarySubKey := ""
	if len(events) == 1 {
		outcome = contracts.DerivationOutcomeSingle
		primarySubKey = events[0].SubIdempotencyKey
	}

	decision := contracts.DerivationDecision{
		ID:                     decisionID(parentEventID, primarySubKey),
		ParentEventID:          parentEventID,
		ParentIdempotencyKey:   parentIdempotencyKey,
		SubIdempotencyKey:      primarySubKey,
		Outcome:                outcome,
		DerivedCount:           len(events),
		RuleID:                 input.Rule.ID,
		RuleVersion:            input.Rule.Version,
		ReasonCode:             input.Rule.ReasonCode,
		KnowledgeReleaseID:     input.KnowledgeRelease.ID,
		EventDictionaryVersion: input.KnowledgeRelease.EventDictionaryVersion,
		DataDictionaryVersion:  input.KnowledgeRelease.DataDictionaryVersion,
		ContractSchemaVersion:  input.KnowledgeRelease.ContractSchemaVersion,
		DecidedAt:              decidedAt,
	}

	supporting := make([]contracts.DerivationDecision, 0, len(events))
	if outcome == contracts.DerivationOutcomeMultiple {
		for i := range events {
			perEvent := decision
			perEvent.ID = decisionID(parentEventID, events[i].SubIdempotencyKey)
			perEvent.SubIdempotencyKey = events[i].SubIdempotencyKey
			supporting = append(supporting, perEvent)
			events[i].DerivationDecisionID = perEvent.ID
		}
	} else {
		events[0].DerivationDecisionID = decision.ID
	}

	result := DerivationResult{
		Decision:            decision,
		SupportingDecisions: supporting,
		Events:              events,
	}
	if err := result.Validate(); err != nil {
		return DerivationResult{}, err
	}
	return result, nil
}

func validateParentEvent(event contracts.EconomicEvent) error {
	required := map[string]string{
		"event_id":        event.Envelope.EventID,
		"idempotency_key": event.Envelope.IdempotencyKey,
		"tenant_id":       event.Envelope.TenantID,
		"company_id":      event.Envelope.CompanyID,
	}
	for field, value := range required {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%w: %s is required", ErrInvalidDerivationInput, field)
		}
	}
	return nil
}

func buildEvent(parent contracts.EconomicEvent, input DerivationInput, spec DerivativeSpec, seq int) (contracts.DerivedFinancialEvent, error) {
	if err := spec.validate(); err != nil {
		return contracts.DerivedFinancialEvent{}, err
	}
	occurredAt := spec.OccurredAt
	if occurredAt.IsZero() {
		occurredAt = parent.Envelope.OccurredAt
	}
	effectiveAt := spec.EffectiveAt
	if effectiveAt.IsZero() {
		effectiveAt = parent.Envelope.EffectiveAt
	}
	ledgerID := spec.LedgerID
	if ledgerID == "" {
		ledgerID = parent.Envelope.LedgerID
	}
	sourceSystem := spec.SourceSystem
	if sourceSystem == "" {
		sourceSystem = parent.Envelope.SourceSystem
	}

	subKey := contracts.ComputeSubIdempotencyKey(
		parent.Envelope.IdempotencyKey,
		spec.FinancialEventCode,
		spec.SourceLineKey,
		spec.SemanticTargetKey,
		spec.BusinessDiscriminator,
	)
	event := contracts.DerivedFinancialEvent{
		DerivedEventID:         derivedEventID(parent.Envelope.EventID, subKey),
		ParentEventID:          parent.Envelope.EventID,
		ParentIdempotencyKey:   parent.Envelope.IdempotencyKey,
		SubIdempotencyKey:      subKey,
		TenantID:               parent.Envelope.TenantID,
		CompanyID:              parent.Envelope.CompanyID,
		LedgerID:               ledgerID,
		SourceSystem:           sourceSystem,
		FinancialEventCode:     spec.FinancialEventCode,
		SourceLineKey:          spec.SourceLineKey,
		SemanticTargetKey:      spec.SemanticTargetKey,
		BusinessDiscriminator:  spec.BusinessDiscriminator,
		DerivedSeq:             seq,
		RuleID:                 input.Rule.ID,
		RuleVersion:            input.Rule.Version,
		KnowledgeReleaseID:     input.KnowledgeRelease.ID,
		EventDictionaryVersion: input.KnowledgeRelease.EventDictionaryVersion,
		DataDictionaryVersion:  input.KnowledgeRelease.DataDictionaryVersion,
		ContractSchemaVersion:  input.KnowledgeRelease.ContractSchemaVersion,
		Status:                 contracts.DerivedStatusPending,
		PostingSetID:           spec.PostingSetID,
		PostingPolicy:          spec.PostingPolicy,
		Currency:               spec.Amount.Currency(),
		Amount:                 spec.Amount,
		OccurredAt:             occurredAt.UTC(),
		EffectiveAt:            effectiveAt.UTC(),
	}
	if event.SubIdempotencyKey != event.ExpectedSubIdempotencyKey() {
		return contracts.DerivedFinancialEvent{}, fmt.Errorf("%w: derived identity mismatch", ErrInvalidDerivationResult)
	}
	return event, nil
}

func lessDerivative(a, b DerivativeSpec) bool {
	if a.FinancialEventCode != b.FinancialEventCode {
		return a.FinancialEventCode < b.FinancialEventCode
	}
	if a.SourceLineKey != b.SourceLineKey {
		return a.SourceLineKey < b.SourceLineKey
	}
	if a.SemanticTargetKey != b.SemanticTargetKey {
		return a.SemanticTargetKey < b.SemanticTargetKey
	}
	return a.BusinessDiscriminator < b.BusinessDiscriminator
}

func derivedEventID(parentEventID, subKey string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("ufis-derived-event-v1\x00"+parentEventID+"\x00"+subKey)).String()
}

func decisionID(parentEventID, subKey string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("ufis-derivation-decision-v1\x00"+parentEventID+"\x00"+subKey)).String()
}
