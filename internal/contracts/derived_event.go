package contracts

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	// ErrDerivationIdentityCollision means two derived events from the same
	// parent produced the same semantic sub-idempotency key. This is a
	// derivation defect and must fail closed instead of being repaired by
	// appending DerivedSeq or another silently changing value.
	ErrDerivationIdentityCollision = errors.New("derivation identity collision")
	// ErrInvalidDerivedFinancialEvent indicates a malformed derived event.
	ErrInvalidDerivedFinancialEvent = errors.New("invalid derived financial event")
	// ErrInvalidDerivationDecision indicates a decision that cannot prove its
	// outcome, especially NO_FINANCIAL_IMPACT without rule and reason evidence.
	ErrInvalidDerivationDecision = errors.New("invalid derivation decision")
	// ErrUnknownDerivationOutcome indicates an unsupported 0/1/N outcome.
	ErrUnknownDerivationOutcome = errors.New("unknown derivation outcome")
	// ErrUnknownDerivedEventStatus indicates an unsupported derived lifecycle
	// status.
	ErrUnknownDerivedEventStatus = errors.New("unknown derived event status")
)

// DerivationOutcome describes the cardinality decision for one parent
// operational event under UFIS.
type DerivationOutcome string

const (
	// DerivationOutcomeNoImpact means the parent produced zero financial events
	// and is represented by a substantiated NO_FINANCIAL_IMPACT decision.
	DerivationOutcomeNoImpact DerivationOutcome = "NO_FINANCIAL_IMPACT"
	// DerivationOutcomeSingle means the parent produced exactly one derived
	// financial event.
	DerivationOutcomeSingle DerivationOutcome = "SINGLE_DERIVATION"
	// DerivationOutcomeMultiple means the parent produced two or more derived
	// financial events.
	DerivationOutcomeMultiple DerivationOutcome = "MULTIPLE_DERIVATIONS"
)

// Valid reports whether the outcome belongs to the published 0/1/N contract.
func (o DerivationOutcome) Valid() bool {
	switch o {
	case DerivationOutcomeNoImpact, DerivationOutcomeSingle, DerivationOutcomeMultiple:
		return true
	default:
		return false
	}
}

// DerivedEventStatus is intentionally separate from EventStatus so an
// operational parent status is never overloaded with the status of one of its
// derived financial events.
type DerivedEventStatus string

const (
	DerivedStatusPending       DerivedEventStatus = "PENDING"
	DerivedStatusSubmitted     DerivedEventStatus = "SUBMITTED"
	DerivedStatusPosted        DerivedEventStatus = "POSTED"
	DerivedStatusDeferred      DerivedEventStatus = "DEFERRED"
	DerivedStatusNotApplicable DerivedEventStatus = "NOT_APPLICABLE"
	DerivedStatusFailed        DerivedEventStatus = "FAILED"
	DerivedStatusReversed      DerivedEventStatus = "REVERSED"
)

// Valid reports whether the derived status belongs to the published contract.
func (s DerivedEventStatus) Valid() bool {
	switch s {
	case DerivedStatusPending, DerivedStatusSubmitted, DerivedStatusPosted,
		DerivedStatusDeferred, DerivedStatusNotApplicable, DerivedStatusFailed, DerivedStatusReversed:
		return true
	default:
		return false
	}
}

// DerivedFinancialEvent is one financial event derived from an operational
// parent event. Its identity is semantic and version-pinned; DerivedSeq is an
// ordering/display value only and is never part of SubIdempotencyKey.
type DerivedFinancialEvent struct {
	DerivedEventID string `json:"derived_event_id"`

	ParentEventID        string `json:"parent_event_id"`
	ParentIdempotencyKey string `json:"parent_idempotency_key"`
	SubIdempotencyKey    string `json:"sub_idempotency_key"`

	TenantID     string `json:"tenant_id"`
	CompanyID    string `json:"company_id"`
	LedgerID     string `json:"ledger_id,omitempty"`
	SourceSystem string `json:"source_system,omitempty"`

	FinancialEventCode    string `json:"financial_event_code"`
	SourceLineKey         string `json:"source_line_key"`
	SemanticTargetKey     string `json:"semantic_target_key"`
	BusinessDiscriminator string `json:"business_discriminator,omitempty"`

	// DerivedSeq is deterministic presentation order, not identity.
	DerivedSeq int `json:"derived_seq"`

	RuleID      string `json:"rule_id"`
	RuleVersion string `json:"rule_version"`

	MappingID      string `json:"mapping_id,omitempty"`
	MappingVersion string `json:"mapping_version,omitempty"`

	KnowledgeReleaseID     string `json:"knowledge_release_id"`
	EventDictionaryVersion string `json:"event_dictionary_version"`
	DataDictionaryVersion  string `json:"data_dictionary_version"`
	ContractSchemaVersion  string `json:"contract_schema_version"`

	DerivationDecisionID string `json:"derivation_decision_id"`
	ReversalOfEventID    string `json:"reversal_of_event_id,omitempty"`

	Status DerivedEventStatus `json:"derived_status"`

	PostingSetID  string        `json:"posting_set_id,omitempty"`
	PostingPolicy PostingPolicy `json:"posting_policy,omitempty"`

	Currency string `json:"currency"`
	Amount   Money  `json:"amount"`

	OccurredAt  time.Time `json:"occurred_at"`
	EffectiveAt time.Time `json:"effective_at"`
}

// PostingPolicy determines whether siblings must all post or may complete
// independently under ADQ-07.
type PostingPolicy string

const (
	PostingPolicyAtomic      PostingPolicy = "ATOMIC"
	PostingPolicyIndependent PostingPolicy = "INDEPENDENT"
)

func (p PostingPolicy) Valid() bool {
	return p == PostingPolicyAtomic || p == PostingPolicyIndependent
}

// RuleEvaluation is immutable evidence for one rule decision on one derived
// event. It is stored separately from DerivationDecision because multiple
// children of one parent may independently be NOT_APPLICABLE.
type RuleEvaluation struct {
	ID                       string    `json:"id"`
	DerivedEventID           string    `json:"derived_event_id"`
	Outcome                  string    `json:"outcome"`
	ReasonCode               string    `json:"reason_code"`
	RuleID                   string    `json:"rule_id"`
	RuleVersion              string    `json:"rule_version"`
	KnowledgeReleaseID       string    `json:"knowledge_release_id"`
	EventDictionaryVersion   string    `json:"event_dictionary_version"`
	DataDictionaryVersion    string    `json:"data_dictionary_version"`
	FinancialRulesVersion    string    `json:"financial_rules_version"`
	AccountingMappingVersion string    `json:"accounting_mapping_version"`
	ContractSchemaVersion    string    `json:"contract_schema_version"`
	MeasuredAmount           Money     `json:"measured_amount"`
	EvaluatedAt              time.Time `json:"evaluated_at"`
}

// DerivationDecision records the deterministic 0/1/N outcome selected for a
// parent event (or for one of its derived events). A NO_FINANCIAL_IMPACT row is
// the mandatory evidence for StatusNoFinancialImpact.
type DerivationDecision struct {
	ID string `json:"decision_id"`

	ParentEventID        string `json:"parent_event_id"`
	ParentIdempotencyKey string `json:"parent_idempotency_key"`

	// SubIdempotencyKey is empty for a zero-impact decision. It may be empty
	// for a parent-level MULTIPLE_DERIVATIONS decision, or populated for a
	// per-derived-event decision.
	SubIdempotencyKey string `json:"sub_idempotency_key,omitempty"`

	Outcome      DerivationOutcome `json:"outcome"`
	DerivedCount int               `json:"derived_count"`

	RuleID      string `json:"rule_id"`
	RuleVersion string `json:"rule_version"`
	ReasonCode  string `json:"reason_code"`

	KnowledgeReleaseID     string `json:"knowledge_release_id"`
	EventDictionaryVersion string `json:"event_dictionary_version"`
	DataDictionaryVersion  string `json:"data_dictionary_version"`
	ContractSchemaVersion  string `json:"contract_schema_version"`

	DecidedAt time.Time `json:"decided_at"`
}

// ComputeSubIdempotencyKey returns the deterministic semantic identity of one
// derived event inside its parent. It intentionally excludes DerivedSeq.
//
// The canonical payload is versioned so a future formula change cannot silently
// reinterpret historical keys.
func ComputeSubIdempotencyKey(parentIdempotencyKey, financialEventCode, sourceLineKey, semanticTargetKey, businessDiscriminator string) string {
	payload := struct {
		FormulaVersion        string `json:"formula_version"`
		ParentIdempotencyKey  string `json:"parent_idempotency_key"`
		FinancialEventCode    string `json:"financial_event_code"`
		SourceLineKey         string `json:"source_line_key"`
		SemanticTargetKey     string `json:"semantic_target_key"`
		BusinessDiscriminator string `json:"business_discriminator"`
	}{
		FormulaVersion:        "ufis-sub-idempotency-v1",
		ParentIdempotencyKey:  parentIdempotencyKey,
		FinancialEventCode:    financialEventCode,
		SourceLineKey:         sourceLineKey,
		SemanticTargetKey:     semanticTargetKey,
		BusinessDiscriminator: businessDiscriminator,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		// The payload contains only strings, so JSON marshaling cannot fail for
		// any valid Go string. Keep a defensive panic rather than returning a
		// non-deterministic or empty identity.
		panic(fmt.Sprintf("contracts: encode semantic identity: %v", err))
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

// ExpectedSubIdempotencyKey computes the key dictated by the event's semantic
// fields. Callers must persist this value, not a sequence-based substitute.
func (e DerivedFinancialEvent) ExpectedSubIdempotencyKey() string {
	return ComputeSubIdempotencyKey(
		e.ParentIdempotencyKey,
		e.FinancialEventCode,
		e.SourceLineKey,
		e.SemanticTargetKey,
		e.BusinessDiscriminator,
	)
}

// Validate checks the derived event's mandatory lineage, version, status, and
// semantic identity. It fails closed when the stored key does not match the
// canonical formula.
func (e DerivedFinancialEvent) Validate() error {
	required := map[string]string{
		"derived_event_id":         e.DerivedEventID,
		"parent_event_id":          e.ParentEventID,
		"parent_idempotency_key":   e.ParentIdempotencyKey,
		"sub_idempotency_key":      e.SubIdempotencyKey,
		"tenant_id":                e.TenantID,
		"company_id":               e.CompanyID,
		"financial_event_code":     e.FinancialEventCode,
		"source_line_key":          e.SourceLineKey,
		"semantic_target_key":      e.SemanticTargetKey,
		"rule_id":                  e.RuleID,
		"rule_version":             e.RuleVersion,
		"knowledge_release_id":     e.KnowledgeReleaseID,
		"event_dictionary_version": e.EventDictionaryVersion,
		"data_dictionary_version":  e.DataDictionaryVersion,
		"contract_schema_version":  e.ContractSchemaVersion,
		"derivation_decision_id":   e.DerivationDecisionID,
	}
	for field, value := range required {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%w: %s is required", ErrInvalidDerivedFinancialEvent, field)
		}
	}
	if e.DerivedSeq < 0 {
		return fmt.Errorf("%w: derived_seq must be non-negative", ErrInvalidDerivedFinancialEvent)
	}
	if !e.Status.Valid() {
		return fmt.Errorf("%w: %q", ErrUnknownDerivedEventStatus, e.Status)
	}
	if e.Amount.Currency() == "" {
		return fmt.Errorf("%w: amount currency is required", ErrInvalidDerivedFinancialEvent)
	}
	if e.Currency != e.Amount.Currency() {
		return fmt.Errorf("%w: currency %q does not match amount currency %q", ErrInvalidDerivedFinancialEvent, e.Currency, e.Amount.Currency())
	}
	if err := e.Amount.ValidatePrecision(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidDerivedFinancialEvent, err)
	}
	if e.OccurredAt.IsZero() || e.EffectiveAt.IsZero() {
		return fmt.Errorf("%w: occurred_at and effective_at are required", ErrInvalidDerivedFinancialEvent)
	}
	if e.SubIdempotencyKey != e.ExpectedSubIdempotencyKey() {
		return fmt.Errorf("%w: sub_idempotency_key does not match the semantic identity formula", ErrInvalidDerivedFinancialEvent)
	}
	if e.ReversalOfEventID != "" && e.ReversalOfEventID == e.DerivedEventID {
		return fmt.Errorf("%w: an event cannot reverse itself", ErrInvalidDerivedFinancialEvent)
	}
	return nil
}

// Validate checks the decision's evidence. A NO_FINANCIAL_IMPACT decision must
// carry an empty sub-key, a zero count, and non-empty rule, version, reason,
// and knowledge-release references.
func (d DerivationDecision) Validate() error {
	required := map[string]string{
		"decision_id":              d.ID,
		"parent_event_id":          d.ParentEventID,
		"parent_idempotency_key":   d.ParentIdempotencyKey,
		"rule_id":                  d.RuleID,
		"rule_version":             d.RuleVersion,
		"reason_code":              d.ReasonCode,
		"knowledge_release_id":     d.KnowledgeReleaseID,
		"event_dictionary_version": d.EventDictionaryVersion,
		"data_dictionary_version":  d.DataDictionaryVersion,
		"contract_schema_version":  d.ContractSchemaVersion,
	}
	for field, value := range required {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%w: %s is required", ErrInvalidDerivationDecision, field)
		}
	}
	if !d.Outcome.Valid() {
		return fmt.Errorf("%w: %q", ErrUnknownDerivationOutcome, d.Outcome)
	}
	switch d.Outcome {
	case DerivationOutcomeNoImpact:
		if d.SubIdempotencyKey != "" {
			return fmt.Errorf("%w: zero impact must not carry a sub-idempotency key", ErrInvalidDerivationDecision)
		}
		if d.DerivedCount != 0 {
			return fmt.Errorf("%w: zero impact must have derived_count 0", ErrInvalidDerivationDecision)
		}
	case DerivationOutcomeSingle:
		if strings.TrimSpace(d.SubIdempotencyKey) == "" {
			return fmt.Errorf("%w: single derivation requires a sub-idempotency key", ErrInvalidDerivationDecision)
		}
		if d.DerivedCount != 1 {
			return fmt.Errorf("%w: single derivation must have derived_count 1", ErrInvalidDerivationDecision)
		}
	case DerivationOutcomeMultiple:
		if d.DerivedCount < 2 {
			return fmt.Errorf("%w: multiple derivations require derived_count >= 2", ErrInvalidDerivationDecision)
		}
	}
	if d.DecidedAt.IsZero() {
		return fmt.Errorf("%w: decided_at is required", ErrInvalidDerivationDecision)
	}
	return nil
}

// ValidateDerivedIdentities proves that all derived events from the same
// parent have distinct semantic sub-keys. It returns
// ErrDerivationIdentityCollision on the first duplicate.
func ValidateDerivedIdentities(events []DerivedFinancialEvent) error {
	seen := make(map[string]struct{}, len(events))
	for _, event := range events {
		key := event.SubIdempotencyKey
		if key == "" {
			key = event.ExpectedSubIdempotencyKey()
		}
		scope := event.ParentEventID + "\x00" + key
		if _, exists := seen[scope]; exists {
			return fmt.Errorf("%w: parent %s sub-idempotency key %s", ErrDerivationIdentityCollision, event.ParentEventID, key)
		}
		seen[scope] = struct{}{}
	}
	return nil
}
