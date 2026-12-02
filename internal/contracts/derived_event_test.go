package contracts

import (
	"errors"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func validDerivedEvent(t *testing.T) DerivedFinancialEvent {
	t.Helper()
	rawAmount, err := decimal.NewFromString("115.00")
	if err != nil {
		t.Fatal(err)
	}
	amount, err := NewMoney(rawAmount, "SAR")
	if err != nil {
		t.Fatal(err)
	}
	event := DerivedFinancialEvent{
		DerivedEventID:         "derived-1",
		ParentEventID:          "parent-1",
		ParentIdempotencyKey:   "parent-idem-1",
		TenantID:               "tenant-1",
		CompanyID:              "company-1",
		FinancialEventCode:     "SALE_REVENUE",
		SourceLineKey:          "line-1",
		SemanticTargetKey:      "REVENUE",
		BusinessDiscriminator:  "NET",
		DerivedSeq:             0,
		RuleID:                 "rule-1",
		RuleVersion:            "1",
		KnowledgeReleaseID:     "release-1",
		EventDictionaryVersion: "2026.1",
		DataDictionaryVersion:  "2026.1",
		ContractSchemaVersion:  "1.0",
		DerivationDecisionID:   "decision-1",
		Status:                 DerivedStatusPending,
		Currency:               "SAR",
		Amount:                 amount,
		OccurredAt:             time.Now().UTC(),
		EffectiveAt:            time.Now().UTC(),
	}
	event.SubIdempotencyKey = event.ExpectedSubIdempotencyKey()
	return event
}

func TestComputeSubIdempotencyKeyIgnoresDerivedSeq(t *testing.T) {
	first := ComputeSubIdempotencyKey("parent", "SALE_REVENUE", "line-1", "REVENUE", "NET")
	second := ComputeSubIdempotencyKey("parent", "SALE_REVENUE", "line-1", "REVENUE", "NET")
	if first != second {
		t.Fatalf("same semantic input produced different keys: %q != %q", first, second)
	}
	if len(first) != 64 {
		t.Fatalf("key length = %d, want 64 hex chars", len(first))
	}
}

func TestComputeSubIdempotencyKeyChangesWithSemanticFields(t *testing.T) {
	base := ComputeSubIdempotencyKey("parent", "SALE_REVENUE", "line-1", "REVENUE", "NET")
	cases := map[string]string{
		"parent":                 ComputeSubIdempotencyKey("other-parent", "SALE_REVENUE", "line-1", "REVENUE", "NET"),
		"financial event code":   ComputeSubIdempotencyKey("parent", "SALE_TAX", "line-1", "REVENUE", "NET"),
		"source line key":        ComputeSubIdempotencyKey("parent", "SALE_REVENUE", "line-2", "REVENUE", "NET"),
		"semantic target key":    ComputeSubIdempotencyKey("parent", "SALE_REVENUE", "line-1", "TAX", "NET"),
		"business discriminator": ComputeSubIdempotencyKey("parent", "SALE_REVENUE", "line-1", "REVENUE", "GROSS"),
	}
	for name, got := range cases {
		if got == base {
			t.Errorf("changing %s did not change the semantic key", name)
		}
	}
}

func TestDerivedIdentityIsStableAcrossOrder(t *testing.T) {
	first := validDerivedEvent(t)
	second := validDerivedEvent(t)
	second.DerivedEventID = "derived-2"
	second.SourceLineKey = "line-2"
	second.SubIdempotencyKey = second.ExpectedSubIdempotencyKey()

	first.DerivedSeq = 0
	second.DerivedSeq = 1
	if err := ValidateDerivedIdentities([]DerivedFinancialEvent{first, second}); err != nil {
		t.Fatalf("distinct semantic identities rejected: %v", err)
	}

	first.DerivedSeq = 5
	second.DerivedSeq = 0
	if first.SubIdempotencyKey != first.ExpectedSubIdempotencyKey() {
		t.Fatal("DerivedSeq changed the key")
	}
	if err := ValidateDerivedIdentities([]DerivedFinancialEvent{second, first}); err != nil {
		t.Fatalf("reversing order changed validity: %v", err)
	}
}

func TestDerivedIdentityCollisionFailsClosed(t *testing.T) {
	first := validDerivedEvent(t)
	second := validDerivedEvent(t)
	second.DerivedEventID = "derived-2"
	second.DerivedSeq = 99
	second.SubIdempotencyKey = second.ExpectedSubIdempotencyKey()

	err := ValidateDerivedIdentities([]DerivedFinancialEvent{first, second})
	if !errors.Is(err, ErrDerivationIdentityCollision) {
		t.Fatalf("collision error = %v, want ErrDerivationIdentityCollision", err)
	}
}

func TestDerivedFinancialEventRequiresCanonicalIdentityAndVersions(t *testing.T) {
	event := validDerivedEvent(t)
	if err := event.Validate(); err != nil {
		t.Fatalf("valid derived event rejected: %v", err)
	}

	tampered := event
	tampered.SubIdempotencyKey = "not-the-canonical-key"
	if err := tampered.Validate(); !errors.Is(err, ErrInvalidDerivedFinancialEvent) {
		t.Fatalf("tampered key error = %v, want ErrInvalidDerivedFinancialEvent", err)
	}

	missingRelease := event
	missingRelease.KnowledgeReleaseID = ""
	if err := missingRelease.Validate(); !errors.Is(err, ErrInvalidDerivedFinancialEvent) {
		t.Fatalf("missing release error = %v, want ErrInvalidDerivedFinancialEvent", err)
	}

	missingLineKey := event
	missingLineKey.SourceLineKey = ""
	if err := missingLineKey.Validate(); !errors.Is(err, ErrInvalidDerivedFinancialEvent) {
		t.Fatalf("missing source line key error = %v, want ErrInvalidDerivedFinancialEvent", err)
	}

	currencyMismatch := event
	currencyMismatch.Currency = "USD"
	if err := currencyMismatch.Validate(); !errors.Is(err, ErrInvalidDerivedFinancialEvent) {
		t.Fatalf("currency mismatch error = %v, want ErrInvalidDerivedFinancialEvent", err)
	}

	unknownStatus := event
	unknownStatus.Status = DerivedEventStatus("UNKNOWN")
	if err := unknownStatus.Validate(); !errors.Is(err, ErrUnknownDerivedEventStatus) {
		t.Fatalf("unknown status error = %v, want ErrUnknownDerivedEventStatus", err)
	}
}

func TestDerivationDecisionRequiresEvidenceForNoImpact(t *testing.T) {
	decision := DerivationDecision{
		ID:                     "decision-1",
		ParentEventID:          "parent-1",
		ParentIdempotencyKey:   "parent-idem-1",
		Outcome:                DerivationOutcomeNoImpact,
		DerivedCount:           0,
		RuleID:                 "rule-1",
		RuleVersion:            "1",
		ReasonCode:             "INVOICE_NOT_RECOGNIZED",
		KnowledgeReleaseID:     "release-1",
		EventDictionaryVersion: "2026.1",
		DataDictionaryVersion:  "2026.1",
		ContractSchemaVersion:  "1.0",
		DecidedAt:              time.Now().UTC(),
	}
	if err := decision.Validate(); err != nil {
		t.Fatalf("valid no-impact decision rejected: %v", err)
	}

	withoutRule := decision
	withoutRule.RuleID = ""
	if err := withoutRule.Validate(); !errors.Is(err, ErrInvalidDerivationDecision) {
		t.Fatalf("missing rule error = %v, want ErrInvalidDerivationDecision", err)
	}

	withoutReason := decision
	withoutReason.ReasonCode = ""
	if err := withoutReason.Validate(); !errors.Is(err, ErrInvalidDerivationDecision) {
		t.Fatalf("missing reason error = %v, want ErrInvalidDerivationDecision", err)
	}

	withSubKey := decision
	withSubKey.SubIdempotencyKey = "not-empty"
	if err := withSubKey.Validate(); !errors.Is(err, ErrInvalidDerivationDecision) {
		t.Fatalf("no-impact with sub-key error = %v, want ErrInvalidDerivationDecision", err)
	}
}

func TestDerivationDecisionCardinality(t *testing.T) {
	base := DerivationDecision{
		ID:                     "decision-1",
		ParentEventID:          "parent-1",
		ParentIdempotencyKey:   "parent-idem-1",
		RuleID:                 "rule-1",
		RuleVersion:            "1",
		ReasonCode:             "RECOGNIZED",
		KnowledgeReleaseID:     "release-1",
		EventDictionaryVersion: "2026.1",
		DataDictionaryVersion:  "2026.1",
		ContractSchemaVersion:  "1.0",
		DecidedAt:              time.Now().UTC(),
	}

	single := base
	single.Outcome = DerivationOutcomeSingle
	single.SubIdempotencyKey = "sub-1"
	single.DerivedCount = 1
	if err := single.Validate(); err != nil {
		t.Fatalf("single decision rejected: %v", err)
	}
	single.DerivedCount = 2
	if err := single.Validate(); !errors.Is(err, ErrInvalidDerivationDecision) {
		t.Fatalf("single with count 2 error = %v, want ErrInvalidDerivationDecision", err)
	}

	multiple := base
	multiple.Outcome = DerivationOutcomeMultiple
	multiple.DerivedCount = 2
	if err := multiple.Validate(); err != nil {
		t.Fatalf("parent-level multiple decision rejected: %v", err)
	}
	multiple.SubIdempotencyKey = "sub-1"
	if err := multiple.Validate(); err != nil {
		t.Fatalf("per-derived multiple decision rejected: %v", err)
	}
	multiple.DerivedCount = 1
	if err := multiple.Validate(); !errors.Is(err, ErrInvalidDerivationDecision) {
		t.Fatalf("multiple with count 1 error = %v, want ErrInvalidDerivationDecision", err)
	}

	unknown := base
	unknown.Outcome = DerivationOutcome("UNKNOWN")
	if err := unknown.Validate(); !errors.Is(err, ErrUnknownDerivationOutcome) {
		t.Fatalf("unknown outcome error = %v, want ErrUnknownDerivationOutcome", err)
	}
}
