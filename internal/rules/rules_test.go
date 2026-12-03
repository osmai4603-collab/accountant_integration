package rules

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/shopspring/decimal"
)

type fakeRulesStore struct {
	rule    Rule
	ruleErr error

	release    KnowledgeRelease
	releaseErr error

	effectiveScope Scope
	effectiveCode  string
	effectiveAt    time.Time
	releaseLookup  uuid.UUID

	saved   []contracts.DerivationDecision
	saveErr error
}

func (f *fakeRulesStore) EffectiveRule(_ context.Context, scope Scope, eventCode string, effectiveAt time.Time) (Rule, error) {
	f.effectiveScope = scope
	f.effectiveCode = eventCode
	f.effectiveAt = effectiveAt
	if f.ruleErr != nil {
		return Rule{}, f.ruleErr
	}
	return f.rule, nil
}

func (f *fakeRulesStore) KnowledgeRelease(_ context.Context, id uuid.UUID) (KnowledgeRelease, error) {
	f.releaseLookup = id
	if f.releaseErr != nil {
		return KnowledgeRelease{}, f.releaseErr
	}
	return f.release, nil
}

func (f *fakeRulesStore) SaveDecision(_ context.Context, decision contracts.DerivationDecision) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	f.saved = append(f.saved, decision)
	return nil
}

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

func testEvent(t *testing.T, amount string) contracts.DerivedFinancialEvent {
	t.Helper()
	effectiveAt := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	event := contracts.DerivedFinancialEvent{
		DerivedEventID:         "derived-1",
		ParentEventID:          "parent-1",
		ParentIdempotencyKey:   "parent-idem-1",
		SubIdempotencyKey:      contracts.ComputeSubIdempotencyKey("parent-idem-1", "SALE_REVENUE", "line-1", "REVENUE", "NET"),
		TenantID:               "tenant-1",
		CompanyID:              "9f3772f6-5320-4c3d-8f10-9dcf66b59d67",
		FinancialEventCode:     "SALE_REVENUE",
		SourceLineKey:          "line-1",
		SemanticTargetKey:      "REVENUE",
		BusinessDiscriminator:  "NET",
		RuleID:                 "rule-1",
		RuleVersion:            "1",
		KnowledgeReleaseID:     "11111111-1111-1111-1111-111111111111",
		EventDictionaryVersion: "ed-1",
		DataDictionaryVersion:  "dd-1",
		ContractSchemaVersion:  "cs-1",
		Status:                 contracts.DerivedStatusPending,
		Currency:               "SAR",
		Amount:                 testMoney(t, amount, "SAR"),
		OccurredAt:             effectiveAt,
		EffectiveAt:            effectiveAt,
	}
	return event
}

func testRelease(t *testing.T) KnowledgeRelease {
	t.Helper()
	return KnowledgeRelease{
		ID:                       uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		ReleaseCode:              "KR-2026-01",
		EventDictionaryVersion:   "ed-1",
		DataDictionaryVersion:    "dd-1",
		FinancialRulesVersion:    "fr-1",
		AccountingMappingVersion: "am-1",
		ContractSchemaVersion:    "cs-1",
		ScopeType:                ScopeGlobal,
		EffectiveFrom:            time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		IsActive:                 true,
	}
}

func testRule(t *testing.T, outcome contracts.DerivationOutcome, predicate string, release KnowledgeRelease) Rule {
	t.Helper()
	return Rule{
		ID:                   uuid.MustParse("22222222-2222-2222-2222-222222222222"),
		RuleID:               "rule-1",
		Version:              "1",
		NameAr:               "قاعدة",
		Description:          "test rule",
		EventCode:            "SALE_REVENUE",
		EligibilityPredicate: json.RawMessage(predicate),
		RecognitionBasis:     "IFRS_15",
		MeasurementBasis:     "TRANSACTION_AMOUNT",
		ReasonCode:           "RECOGNIZED",
		Outcome:              outcome,
		ReversalPolicy:       ReversalNone,
		ScopeType:            ScopeGlobal,
		KnowledgeReleaseID:   release.ID,
		EffectiveFrom:        time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		IsActive:             true,
	}
}

func newTestService(t *testing.T, store RulesStore) *Service {
	t.Helper()
	service, err := NewEvaluator(store)
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time {
		return time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	}
	return service
}

func TestEvaluateEligiblePinsRuleVersionsAndAmount(t *testing.T) {
	release := testRelease(t)
	rule := testRule(t, contracts.DerivationOutcomeSingle, `{"all":[{"field":"amount","operator":"gt","value":"0"}]}`, release)
	store := &fakeRulesStore{rule: rule, release: release}
	service := newTestService(t, store)
	event := testEvent(t, "100.00")

	evaluation, err := service.Evaluate(context.Background(), event)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if evaluation.Outcome != OutcomeEligible {
		t.Fatalf("outcome = %s, want ELIGIBLE", evaluation.Outcome)
	}
	if evaluation.ReasonCode != rule.ReasonCode {
		t.Fatalf("reason = %q, want %q", evaluation.ReasonCode, rule.ReasonCode)
	}
	if evaluation.RuleID != rule.RuleID || evaluation.RuleVersion != rule.Version {
		t.Fatalf("rule pin = %s/%s, want %s/%s", evaluation.RuleID, evaluation.RuleVersion, rule.RuleID, rule.Version)
	}
	if evaluation.KnowledgeReleaseID != release.ID.String() {
		t.Fatalf("release = %s, want %s", evaluation.KnowledgeReleaseID, release.ID)
	}
	if evaluation.EventDictionaryVersion != release.EventDictionaryVersion ||
		evaluation.DataDictionaryVersion != release.DataDictionaryVersion ||
		evaluation.FinancialRulesVersion != release.FinancialRulesVersion ||
		evaluation.AccountingMappingVersion != release.AccountingMappingVersion ||
		evaluation.ContractSchemaVersion != release.ContractSchemaVersion {
		t.Fatal("evaluation did not pin all five dictionary versions")
	}
	if !evaluation.MeasuredAmount.Equals(event.Amount) {
		t.Fatalf("measured amount = %s %s, want %s %s", evaluation.MeasuredAmount.Amount(), evaluation.MeasuredAmount.Currency(), event.Amount.Amount(), event.Amount.Currency())
	}
	if evaluation.Decision != nil {
		t.Fatal("eligible evaluation must not carry a no-impact decision")
	}
	if store.effectiveCode != event.FinancialEventCode || !store.effectiveAt.Equal(event.EffectiveAt) {
		t.Fatalf("store lookup = %s at %s, want %s at %s", store.effectiveCode, store.effectiveAt, event.FinancialEventCode, event.EffectiveAt)
	}
	if store.effectiveScope.TenantID != event.TenantID || store.effectiveScope.CompanyID.String() != event.CompanyID {
		t.Fatalf("store scope = %+v, want tenant %s company %s", store.effectiveScope, event.TenantID, event.CompanyID)
	}
}

func TestEvaluateRejectsRuleReleaseThatDiffersFromPinnedEventRelease(t *testing.T) {
	release := testRelease(t)
	rule := testRule(t, contracts.DerivationOutcomeSingle, `{}`, release)
	service := newTestService(t, &fakeRulesStore{rule: rule, release: release})
	event := testEvent(t, "10.00")
	event.KnowledgeReleaseID = uuid.NewString()
	if _, err := service.Evaluate(context.Background(), event); !errors.Is(err, ErrInvalidKnowledgeRelease) {
		t.Fatalf("Evaluate() error = %v, want ErrInvalidKnowledgeRelease", err)
	}
}

func TestEvaluateFailsFastOnUnsupportedMeasurementBasis(t *testing.T) {
	release := testRelease(t)
	rule := testRule(t, contracts.DerivationOutcomeSingle, `{}`, release)
	rule.MeasurementBasis = "IFRS_15_VARIABLE_CONSIDERATION"
	service := newTestService(t, &fakeRulesStore{rule: rule, release: release})
	if _, err := service.Evaluate(context.Background(), testEvent(t, "10.00")); !errors.Is(err, ErrUnsupportedMeasurementBasis) {
		t.Fatalf("Evaluate() error = %v, want ErrUnsupportedMeasurementBasis", err)
	}
}

func TestEvaluateRejectProducesValidatedNoImpactDecision(t *testing.T) {
	release := testRelease(t)
	rule := testRule(t, contracts.DerivationOutcomeSingle,
		`{"all":[{"field":"amount","operator":"gt","value":"0"}],"on_miss":"NOT_APPLICABLE"}`, release)
	store := &fakeRulesStore{rule: rule, release: release}
	service := newTestService(t, store)
	event := testEvent(t, "0.00")

	evaluation, err := service.Evaluate(context.Background(), event)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if evaluation.Outcome != OutcomeNotApplicable {
		t.Fatalf("outcome = %s, want NOT_APPLICABLE", evaluation.Outcome)
	}
	if evaluation.ReasonCode == "" {
		t.Fatal("not-applicable evaluation must carry a reason code")
	}
	decision, err := evaluation.NoImpactDecision()
	if err != nil {
		t.Fatalf("require no-impact decision: %v", err)
	}
	if err := decision.Validate(); err != nil {
		t.Fatalf("decision does not validate: %v", err)
	}
	if decision.Outcome != contracts.DerivationOutcomeNoImpact {
		t.Fatalf("decision outcome = %s, want NO_FINANCIAL_IMPACT", decision.Outcome)
	}
	if decision.SubIdempotencyKey != "" || decision.DerivedCount != 0 {
		t.Fatal("no-impact decision must be parent-level with an empty sub-key and zero count")
	}
	if decision.RuleID != rule.RuleID || decision.RuleVersion != rule.Version {
		t.Fatal("decision did not pin the governing rule")
	}
	if decision.ReasonCode != rule.ReasonCode {
		t.Fatal("decision did not pin the reason code")
	}
	if decision.KnowledgeReleaseID != release.ID.String() {
		t.Fatal("decision did not pin the knowledge release")
	}
	if decision.EventDictionaryVersion != release.EventDictionaryVersion ||
		decision.DataDictionaryVersion != release.DataDictionaryVersion ||
		decision.ContractSchemaVersion != release.ContractSchemaVersion {
		t.Fatal("decision did not pin the required dictionary versions")
	}

	saved, err := service.SaveNoImpactDecision(context.Background(), evaluation)
	if err != nil {
		t.Fatalf("save no-impact decision: %v", err)
	}
	if len(store.saved) != 1 || store.saved[0].ID != saved.ID {
		t.Fatal("save method did not receive the validated decision")
	}
}

func TestEvaluateDeferredKeepsMeasuredAmountWithoutDecision(t *testing.T) {
	release := testRelease(t)
	rule := testRule(t, contracts.DerivationOutcomeSingle,
		`{"all":[{"field":"amount","operator":"gt","value":"0"}],"on_miss":"DEFERRED"}`, release)
	store := &fakeRulesStore{rule: rule, release: release}
	service := newTestService(t, store)
	event := testEvent(t, "0.00")

	evaluation, err := service.Evaluate(context.Background(), event)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if evaluation.Outcome != OutcomeDeferred {
		t.Fatalf("outcome = %s, want DEFERRED", evaluation.Outcome)
	}
	if !evaluation.MeasuredAmount.Equals(event.Amount) {
		t.Fatal("deferred evaluation must retain the measured amount")
	}
	if evaluation.Decision != nil {
		t.Fatal("deferred evaluation must not adopt NO_FINANCIAL_IMPACT evidence")
	}
	if _, err := evaluation.NoImpactDecision(); !errors.Is(err, ErrInvalidDecision) {
		t.Fatalf("deferred decision error = %v, want ErrInvalidDecision", err)
	}
}

func TestEvaluateRuleOutcomeNoImpactProducesDecision(t *testing.T) {
	release := testRelease(t)
	rule := testRule(t, contracts.DerivationOutcomeNoImpact, `{}`, release)
	store := &fakeRulesStore{rule: rule, release: release}
	service := newTestService(t, store)

	evaluation, err := service.Evaluate(context.Background(), testEvent(t, "10.00"))
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if evaluation.Outcome != OutcomeNotApplicable {
		t.Fatalf("outcome = %s, want NOT_APPLICABLE", evaluation.Outcome)
	}
	if _, err := evaluation.NoImpactDecision(); err != nil {
		t.Fatalf("documented no-impact decision rejected: %v", err)
	}
}

func TestEvaluateNoImpactRuleCannotSelectEligible(t *testing.T) {
	release := testRelease(t)
	rule := testRule(t, contracts.DerivationOutcomeNoImpact,
		`{"all":[],"on_match":"ELIGIBLE"}`, release)
	store := &fakeRulesStore{rule: rule, release: release}
	service := newTestService(t, store)

	if _, err := service.Evaluate(context.Background(), testEvent(t, "10.00")); !errors.Is(err, ErrInvalidPredicate) {
		t.Fatalf("error = %v, want ErrInvalidPredicate", err)
	}
}

func TestEvaluateNoRuleFailsFast(t *testing.T) {
	store := &fakeRulesStore{ruleErr: ErrRuleNotFound}
	service := newTestService(t, store)

	if _, err := service.Evaluate(context.Background(), testEvent(t, "10.00")); !errors.Is(err, ErrRuleNotFound) {
		t.Fatalf("error = %v, want ErrRuleNotFound", err)
	}
}

func TestEvaluateAmbiguousRuleFailsFast(t *testing.T) {
	store := &fakeRulesStore{ruleErr: ErrAmbiguousRule}
	service := newTestService(t, store)

	if _, err := service.Evaluate(context.Background(), testEvent(t, "10.00")); !errors.Is(err, ErrAmbiguousRule) {
		t.Fatalf("error = %v, want ErrAmbiguousRule", err)
	}
}

func TestEvaluateRejectsInvalidPredicate(t *testing.T) {
	release := testRelease(t)
	rule := testRule(t, contracts.DerivationOutcomeSingle,
		`{"all":[{"field":"unknown_field","operator":"eq","value":"x"}]}`, release)
	store := &fakeRulesStore{rule: rule, release: release}
	service := newTestService(t, store)

	if _, err := service.Evaluate(context.Background(), testEvent(t, "10.00")); !errors.Is(err, ErrInvalidPredicate) {
		t.Fatalf("error = %v, want ErrInvalidPredicate", err)
	}
}

func TestNoImpactDecisionIsMandatory(t *testing.T) {
	evaluation := Evaluation{Outcome: OutcomeNotApplicable}
	if _, err := evaluation.NoImpactDecision(); !errors.Is(err, ErrDecisionRequired) {
		t.Fatalf("missing decision error = %v, want ErrDecisionRequired", err)
	}

	release := testRelease(t)
	decision := contracts.DerivationDecision{
		ID:                     "decision-1",
		ParentEventID:          "parent-1",
		ParentIdempotencyKey:   "parent-idem-1",
		Outcome:                contracts.DerivationOutcomeNoImpact,
		DerivedCount:           0,
		RuleID:                 "rule-1",
		RuleVersion:            "1",
		ReasonCode:             "RECOGNIZED",
		KnowledgeReleaseID:     release.ID.String(),
		EventDictionaryVersion: release.EventDictionaryVersion,
		DataDictionaryVersion:  release.DataDictionaryVersion,
		ContractSchemaVersion:  release.ContractSchemaVersion,
		DecidedAt:              time.Now().UTC(),
	}
	decision.ReasonCode = ""
	evaluation.Decision = &decision
	if _, err := evaluation.NoImpactDecision(); !errors.Is(err, ErrInvalidDecision) {
		t.Fatalf("invalid decision error = %v, want ErrInvalidDecision", err)
	}
}

func TestDecisionIDIsStableForReplay(t *testing.T) {
	release := testRelease(t)
	rule := testRule(t, contracts.DerivationOutcomeNoImpact, `{}`, release)
	store := &fakeRulesStore{rule: rule, release: release}
	service := newTestService(t, store)

	first, err := service.Evaluate(context.Background(), testEvent(t, "10.00"))
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC) }
	second, err := service.Evaluate(context.Background(), testEvent(t, "10.00"))
	if err != nil {
		t.Fatal(err)
	}
	if first.Decision == nil || second.Decision == nil {
		t.Fatal("expected no-impact decisions")
	}
	if first.Decision.ID != second.Decision.ID {
		t.Fatalf("replay produced different decision IDs: %s vs %s", first.Decision.ID, second.Decision.ID)
	}
}

func TestRulesPackageHasNoAccountingOwnership(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	forbidden := []string{
		"accountid",
		"journaldraft",
		"account_id",
		"gl_account",
		"ledger_account",
		"journal_template",
		"internal/mapping",
		"internal/engine/gateway",
		"internal/persistence",
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		body, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		lower := strings.ToLower(string(body))
		for _, term := range forbidden {
			if strings.Contains(lower, term) {
				t.Errorf("%s contains forbidden accounting ownership term %q", name, term)
			}
		}
	}
}
