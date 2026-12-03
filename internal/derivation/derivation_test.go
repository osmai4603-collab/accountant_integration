package derivation

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/shopspring/decimal"
)

var testOccurredAt = time.Date(2026, 3, 1, 9, 30, 0, 0, time.UTC)

func testMoney(t *testing.T, amount, currency string) contracts.Money {
	t.Helper()
	value, err := decimal.NewFromString(amount)
	if err != nil {
		t.Fatal(err)
	}
	money, err := contracts.NewMoney(value, currency)
	if err != nil {
		t.Fatal(err)
	}
	return money
}

func testParentEvent() contracts.EconomicEvent {
	return contracts.EconomicEvent{
		Envelope: contracts.EventEnvelope{
			EventID:        "parent-event-1",
			EventType:      "commerce.sale.completed",
			SchemaVersion:  "1.0",
			TenantID:       "tenant-1",
			CompanyID:      "9f3c75f4-1b08-4f44-a5df-2e18f32f4f7a",
			LedgerID:       "ledger-1",
			SourceSystem:   "pos",
			SourceEventID:  "source-event-1",
			CorrelationID:  "correlation-1",
			IdempotencyKey: "parent-idem-1",
			OccurredAt:     testOccurredAt,
			EffectiveAt:    testOccurredAt.Add(2 * time.Hour),
			ReceivedAt:     testOccurredAt.Add(3 * time.Hour),
		},
		Currency: "SAR",
	}
}

func testRelease() KnowledgeRelease {
	return KnowledgeRelease{
		ID:                       "8b3c8a6e-0a38-4f5e-a7b9-7e8e4c6e6f10",
		EventDictionaryVersion:   "events-2026.1",
		DataDictionaryVersion:    "data-2026.1",
		FinancialRulesVersion:    "rules-2026.1",
		AccountingMappingVersion: "mapping-2026.1",
		ContractSchemaVersion:    "1.0",
	}
}

func testInput(derivatives ...DerivativeSpec) DerivationInput {
	return DerivationInput{
		Rule: RuleRef{
			ID:         "REV-SALE-001",
			Version:    "1",
			ReasonCode: "SALE_RECOGNIZED",
		},
		KnowledgeRelease: testRelease(),
		DecidedAt:        testOccurredAt.Add(4 * time.Hour),
		Derivatives:      derivatives,
	}
}

func saleDerivatives(t *testing.T) []DerivativeSpec {
	t.Helper()
	return []DerivativeSpec{
		{
			FinancialEventCode:    "SALE_REVENUE",
			SourceLineKey:         "line-1",
			SemanticTargetKey:     "REVENUE",
			BusinessDiscriminator: "NET",
			Amount:                testMoney(t, "100.00", "SAR"),
		},
		{
			FinancialEventCode:    "SALE_TAX_PAYABLE",
			SourceLineKey:         "line-1",
			SemanticTargetKey:     "TAX",
			BusinessDiscriminator: "VAT",
			Amount:                testMoney(t, "15.00", "SAR"),
		},
		{
			FinancialEventCode:    "COST_OF_GOODS_SOLD",
			SourceLineKey:         "line-1",
			SemanticTargetKey:     "COGS",
			BusinessDiscriminator: "STOCK",
			Amount:                testMoney(t, "60.00", "SAR"),
		},
		{
			FinancialEventCode:    "SHIPPING_INCOME",
			SourceLineKey:         "line-1",
			SemanticTargetKey:     "REVENUE",
			BusinessDiscriminator: "SHIPPING",
			Amount:                testMoney(t, "10.00", "SAR"),
		},
	}
}

func TestDeriveZeroProducesDocumentedNoImpactDecision(t *testing.T) {
	result, err := NewService().Derive(context.Background(), testParentEvent(), testInput())
	if err != nil {
		t.Fatalf("Derive() error = %v", err)
	}
	if len(result.Events) != 0 || len(result.SupportingDecisions) != 0 {
		t.Fatalf("zero-impact result has events=%d supporting=%d", len(result.Events), len(result.SupportingDecisions))
	}
	decision := result.Decision
	if decision.Outcome != contracts.DerivationOutcomeNoImpact || decision.DerivedCount != 0 || decision.SubIdempotencyKey != "" {
		t.Fatalf("zero-impact decision = %#v", decision)
	}
	if decision.RuleID == "" || decision.RuleVersion == "" || decision.ReasonCode == "" ||
		decision.KnowledgeReleaseID == "" || decision.DecidedAt.IsZero() {
		t.Fatalf("zero-impact decision is missing evidence: %#v", decision)
	}
	if decision.EventDictionaryVersion != testRelease().EventDictionaryVersion ||
		decision.DataDictionaryVersion != testRelease().DataDictionaryVersion ||
		decision.ContractSchemaVersion != testRelease().ContractSchemaVersion {
		t.Fatalf("zero-impact decision pinned wrong versions: %#v", decision)
	}
	if err := result.Validate(); err != nil {
		t.Fatalf("result.Validate() = %v", err)
	}
}

func TestDeriveRequiresDeterministicDecisionTime(t *testing.T) {
	parent := testParentEvent()
	parent.Envelope.ReceivedAt = time.Time{}
	input := testInput()
	input.DecidedAt = time.Time{}
	if _, err := NewService().Derive(context.Background(), parent, input); !errors.Is(err, ErrInvalidDerivationInput) {
		t.Fatalf("Derive() error = %v, want ErrInvalidDerivationInput", err)
	}
}

func TestDeriveSinglePinsSemanticIdentityAndVersions(t *testing.T) {
	parent := testParentEvent()
	input := testInput(DerivativeSpec{
		FinancialEventCode:    "SALE_REVENUE",
		SourceLineKey:         "line-1",
		SemanticTargetKey:     "REVENUE",
		BusinessDiscriminator: "NET",
		Amount:                testMoney(t, "100.00", "SAR"),
	})
	result, err := NewService().Derive(context.Background(), parent, input)
	if err != nil {
		t.Fatalf("Derive() error = %v", err)
	}
	if len(result.Events) != 1 {
		t.Fatalf("events = %d, want 1", len(result.Events))
	}
	event := result.Events[0]
	release := testRelease()
	if event.ParentEventID != parent.Envelope.EventID || event.ParentIdempotencyKey != parent.Envelope.IdempotencyKey {
		t.Fatalf("lineage = %#v", event)
	}
	if event.TenantID != parent.Envelope.TenantID || event.CompanyID != parent.Envelope.CompanyID {
		t.Fatalf("scope = %#v", event)
	}
	if event.LedgerID != parent.Envelope.LedgerID || event.SourceSystem != parent.Envelope.SourceSystem {
		t.Fatalf("ledger/source fallback = %#v", event)
	}
	if event.FinancialEventCode != "SALE_REVENUE" || event.SourceLineKey != "line-1" ||
		event.SemanticTargetKey != "REVENUE" || event.BusinessDiscriminator != "NET" {
		t.Fatalf("semantic fields = %#v", event)
	}
	if event.SubIdempotencyKey != contracts.ComputeSubIdempotencyKey(
		parent.Envelope.IdempotencyKey, "SALE_REVENUE", "line-1", "REVENUE", "NET") {
		t.Fatalf("sub-idempotency key = %q", event.SubIdempotencyKey)
	}
	if event.SubIdempotencyKey != event.ExpectedSubIdempotencyKey() {
		t.Fatal("event key does not match ExpectedSubIdempotencyKey")
	}
	if event.KnowledgeReleaseID != release.ID ||
		event.EventDictionaryVersion != release.EventDictionaryVersion ||
		event.DataDictionaryVersion != release.DataDictionaryVersion ||
		event.ContractSchemaVersion != release.ContractSchemaVersion {
		t.Fatalf("versions = %#v", event)
	}
	if event.RuleID != input.Rule.ID || event.RuleVersion != input.Rule.Version {
		t.Fatalf("rule = %s/%s", event.RuleID, event.RuleVersion)
	}
	if event.DerivationDecisionID != result.Decision.ID {
		t.Fatalf("event decision = %q, want primary %q", event.DerivationDecisionID, result.Decision.ID)
	}
	if event.Status != contracts.DerivedStatusPending {
		t.Fatalf("status = %s", event.Status)
	}
	if event.OccurredAt != parent.Envelope.OccurredAt || event.EffectiveAt != parent.Envelope.EffectiveAt {
		t.Fatalf("timestamps = %s / %s", event.OccurredAt, event.EffectiveAt)
	}
	if result.Decision.Outcome != contracts.DerivationOutcomeSingle ||
		result.Decision.DerivedCount != 1 ||
		result.Decision.SubIdempotencyKey != event.SubIdempotencyKey {
		t.Fatalf("single decision = %#v", result.Decision)
	}
	if err := event.Validate(); err != nil {
		t.Fatalf("event.Validate() = %v", err)
	}
	if err := result.Validate(); err != nil {
		t.Fatalf("result.Validate() = %v", err)
	}
}

func TestDeriveMultipleProducesOneDecisionPerEvent(t *testing.T) {
	result, err := NewService().Derive(context.Background(), testParentEvent(), testInput(saleDerivatives(t)...))
	if err != nil {
		t.Fatalf("Derive() error = %v", err)
	}
	if len(result.Events) != 4 {
		t.Fatalf("events = %d, want 4", len(result.Events))
	}
	if result.Decision.Outcome != contracts.DerivationOutcomeMultiple ||
		result.Decision.DerivedCount != 4 ||
		result.Decision.SubIdempotencyKey != "" {
		t.Fatalf("multiple parent decision = %#v", result.Decision)
	}
	if len(result.SupportingDecisions) != len(result.Events) {
		t.Fatalf("supporting decisions = %d, want %d", len(result.SupportingDecisions), len(result.Events))
	}
	decisions := make(map[string]contracts.DerivationDecision)
	for _, decision := range result.AllDecisions() {
		decisions[decision.ID] = decision
	}
	subKeys := make(map[string]struct{}, len(result.Events))
	for index, event := range result.Events {
		if event.DerivedSeq != index {
			t.Fatalf("event %d DerivedSeq = %d", index, event.DerivedSeq)
		}
		if _, exists := subKeys[event.SubIdempotencyKey]; exists {
			t.Fatalf("duplicate sub-idempotency key %s", event.SubIdempotencyKey)
		}
		subKeys[event.SubIdempotencyKey] = struct{}{}
		if event.DerivationDecisionID == result.Decision.ID {
			t.Fatalf("event %s incorrectly references the parent-level decision", event.DerivedEventID)
		}
		decision, exists := decisions[event.DerivationDecisionID]
		if !exists {
			t.Fatalf("event %s references an unknown decision", event.DerivedEventID)
		}
		if decision.SubIdempotencyKey != event.SubIdempotencyKey {
			t.Fatalf("decision key %q != event key %q", decision.SubIdempotencyKey, event.SubIdempotencyKey)
		}
	}
	if err := result.Validate(); err != nil {
		t.Fatalf("result.Validate() = %v", err)
	}
}

func TestDeriveIdentityIsStableAcrossOrder(t *testing.T) {
	specs := saleDerivatives(t)
	first, err := NewService().Derive(context.Background(), testParentEvent(), testInput(specs...))
	if err != nil {
		t.Fatalf("first Derive() error = %v", err)
	}

	reordered := []DerivativeSpec{specs[3], specs[1], specs[0], specs[2]}
	second, err := NewService().Derive(context.Background(), testParentEvent(), testInput(reordered...))
	if err != nil {
		t.Fatalf("second Derive() error = %v", err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("derivation changed when plan order changed\nfirst: %#v\nsecond: %#v", first, second)
	}

	firstKeys := make(map[string]string, len(first.Events))
	for _, event := range first.Events {
		firstKeys[event.FinancialEventCode] = event.SubIdempotencyKey
	}
	for _, event := range second.Events {
		if firstKeys[event.FinancialEventCode] != event.SubIdempotencyKey {
			t.Fatalf("event %s identity changed: %q != %q", event.FinancialEventCode, firstKeys[event.FinancialEventCode], event.SubIdempotencyKey)
		}
	}
}

func TestDeriveRejectsSemanticCollision(t *testing.T) {
	collision := DerivativeSpec{
		FinancialEventCode:    "SALE_REVENUE",
		SourceLineKey:         "line-1",
		SemanticTargetKey:     "REVENUE",
		BusinessDiscriminator: "NET",
		Amount:                testMoney(t, "100.00", "SAR"),
	}
	duplicate := collision
	duplicate.Amount = testMoney(t, "999.00", "SAR")

	_, err := NewService().Derive(context.Background(), testParentEvent(), testInput(collision, duplicate))
	if !errors.Is(err, contracts.ErrDerivationIdentityCollision) {
		t.Fatalf("Derive() error = %v, want ErrDerivationIdentityCollision", err)
	}
}

func TestDeriveRejectsIncompleteKnowledgeRelease(t *testing.T) {
	input := testInput()
	input.KnowledgeRelease.FinancialRulesVersion = ""
	_, err := NewService().Derive(context.Background(), testParentEvent(), input)
	if !errors.Is(err, ErrInvalidDerivationInput) {
		t.Fatalf("Derive() error = %v, want ErrInvalidDerivationInput", err)
	}
}

func TestDeriveRejectsMissingParentIdempotencyKey(t *testing.T) {
	parent := testParentEvent()
	parent.Envelope.IdempotencyKey = ""
	_, err := NewService().Derive(context.Background(), parent, testInput())
	if !errors.Is(err, ErrInvalidDerivationInput) {
		t.Fatalf("Derive() error = %v, want ErrInvalidDerivationInput", err)
	}
}
