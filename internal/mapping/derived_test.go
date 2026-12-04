package mapping

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/identity"
	"github.com/osmai4603-collab/accountant_integration/internal/routing"
	"github.com/osmai4603-collab/accountant_integration/internal/rules"
	"github.com/shopspring/decimal"
)

type derivedMappingStore struct {
	mapping Mapping
	derived DerivedMapping
	err     error
}

func (s derivedMappingStore) EffectiveMapping(context.Context, identity.TenantContext, string, time.Time) (Mapping, error) {
	if s.err != nil {
		return Mapping{}, s.err
	}
	return s.mapping, nil
}

func (s derivedMappingStore) EffectiveDerivedMapping(context.Context, identity.TenantContext, string, time.Time) (DerivedMapping, error) {
	if s.err != nil {
		return DerivedMapping{}, s.err
	}
	return s.derived, nil
}

func TestMapDerivedBuildsBalancedCommand(t *testing.T) {
	debit, credit := uuid.New(), uuid.New()
	company := uuid.New()
	releaseID := uuid.New()
	template, _ := json.Marshal(map[string]any{
		"journal_id":        uuid.NewString(),
		"debit_account_id":  debit.String(),
		"credit_account_id": credit.String(),
	})
	effectiveFrom := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	service, err := NewService(derivedMappingStore{derived: DerivedMapping{
		ID:                 uuid.New(),
		MappingID:          "map-sale-revenue",
		Version:            "1",
		FinancialEventCode: "SALE_REVENUE",
		FunctionalCurrency: "SAR",
		JournalTemplate:    template,
		KnowledgeReleaseID: releaseID,
		EffectiveFrom:      effectiveFrom,
	}}, "worker")
	if err != nil {
		t.Fatal(err)
	}
	amount, _ := contracts.NewMoney(decimal.RequireFromString("100.00"), "SAR")
	event := contracts.DerivedFinancialEvent{
		DerivedEventID: "d1", ParentEventID: "p1", ParentIdempotencyKey: "idem-parent",
		SubIdempotencyKey:      contracts.ComputeSubIdempotencyKey("idem-parent", "SALE_REVENUE", "line-1", "REVENUE", "NET"),
		TenantID:               "tenant-a",
		CompanyID:              company.String(),
		FinancialEventCode:     "SALE_REVENUE",
		SourceLineKey:          "line-1",
		SemanticTargetKey:      "REVENUE",
		BusinessDiscriminator:  "NET",
		RuleID:                 "rule-1",
		RuleVersion:            "1",
		KnowledgeReleaseID:     releaseID.String(),
		EventDictionaryVersion: "ed1",
		DataDictionaryVersion:  "dd1",
		ContractSchemaVersion:  "cs1",
		DerivationDecisionID:   uuid.NewString(),
		Status:                 contracts.DerivedStatusPending,
		Currency:               "SAR",
		Amount:                 amount,
		OccurredAt:             time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC),
		EffectiveAt:            time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC),
	}
	decision := rules.Evaluation{Outcome: rules.OutcomeEligible, RuleID: "rule-1", RuleVersion: "1", KnowledgeReleaseID: event.KnowledgeReleaseID, MeasuredAmount: amount}
	result, err := service.MapDerived(context.Background(), identity.TenantContext{TenantID: "tenant-a", CompanyID: company, LedgerID: "ledger-a", SourceSystem: "pos"}, event, decision, routing.RouteJournalDraft)
	if err != nil {
		t.Fatal(err)
	}
	if result.Command.IdempotencyKey != event.SubIdempotencyKey {
		t.Fatalf("idempotency key not pinned to sub key: %s", result.Command.IdempotencyKey)
	}
	if result.CommandKey != event.SubIdempotencyKey {
		t.Fatalf("command key = %s, want derived sub-key %s", result.CommandKey, event.SubIdempotencyKey)
	}
	if len(result.Command.Lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(result.Command.Lines))
	}
	var dr, cr decimal.Decimal
	for _, line := range result.Command.Lines {
		dr = dr.Add(line.FunctionalDebit)
		cr = cr.Add(line.FunctionalCredit)
	}
	if !dr.Equal(cr) || !dr.Equal(amount.Amount()) {
		t.Fatalf("unbalanced or wrong amount: dr=%s cr=%s", dr, cr)
	}
}

func TestMapDerivedManySplitsIntoIndependentlyBalancedDrafts(t *testing.T) {
	company := uuid.New()
	debitA, creditA, debitB, creditB := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	releaseID := uuid.New()
	store := derivedMappingStore{derived: DerivedMapping{
		ID: uuid.New(), MappingID: "split-map", Version: "2", FinancialEventCode: "SALE_REVENUE",
		FunctionalCurrency: "SAR", KnowledgeReleaseID: releaseID, EffectiveFrom: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		JournalTemplate: mustJSON(t, map[string]any{"journal_drafts": []any{
			map[string]any{"key": "north", "journal_id": uuid.NewString(), "debit_account_id": debitA.String(), "credit_account_id": creditA.String(), "amount_ratio": "0.60"},
			map[string]any{"key": "south", "journal_id": uuid.NewString(), "debit_account_id": debitB.String(), "credit_account_id": creditB.String(), "amount_ratio": "0.40"},
		}}),
	}}
	service, err := NewService(store, "worker")
	if err != nil {
		t.Fatal(err)
	}
	event := mapTestDerivedEvent(t, company, releaseID, "100.00")
	decision := rules.Evaluation{Outcome: rules.OutcomeEligible, RuleID: "rule-1", RuleVersion: "1", KnowledgeReleaseID: releaseID.String(), MeasuredAmount: event.Amount}
	results, err := service.MapDerivedMany(context.Background(), identity.TenantContext{TenantID: "tenant-a", CompanyID: company, LedgerID: "ledger-a", SourceSystem: "pos"}, event, decision, routing.RouteJournalDraft)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("drafts = %d, want 2", len(results))
	}
	if results[0].CommandKey == results[1].CommandKey || results[0].Command.IdempotencyKey == results[1].Command.IdempotencyKey {
		t.Fatal("multi-draft command keys must be distinct")
	}
	amounts := make([]decimal.Decimal, 0, 2)
	for _, result := range results {
		if len(result.Command.Lines) != 2 {
			t.Fatalf("lines = %d, want 2", len(result.Command.Lines))
		}
		var debits, credits decimal.Decimal
		for _, line := range result.Command.Lines {
			debits = debits.Add(line.FunctionalDebit)
			credits = credits.Add(line.FunctionalCredit)
		}
		if !debits.Equal(credits) {
			t.Fatalf("unbalanced draft: debit=%s credit=%s", debits, credits)
		}
		amounts = append(amounts, debits)
	}
	if !amounts[0].Equal(decimal.RequireFromString("60")) || !amounts[1].Equal(decimal.RequireFromString("40")) {
		t.Fatalf("split amounts = %s, %s; want 60 and 40", amounts[0], amounts[1])
	}
	if !errors.Is(func() error {
		_, err := service.MapDerived(context.Background(), identity.TenantContext{TenantID: "tenant-a", CompanyID: company}, event, decision, routing.RouteJournalDraft)
		return err
	}(), ErrMultipleDerivedDrafts) {
		t.Fatal("compatibility MapDerived must reject a multi-draft template")
	}
}

func TestMapDerivedManyRejectsInvalidSplitAndReleaseMismatch(t *testing.T) {
	company := uuid.New()
	releaseID := uuid.New()
	service, err := NewService(derivedMappingStore{derived: DerivedMapping{
		ID: uuid.New(), MappingID: "split-map", Version: "1", FinancialEventCode: "SALE_REVENUE",
		FunctionalCurrency: "SAR", KnowledgeReleaseID: releaseID, EffectiveFrom: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		JournalTemplate: mustJSON(t, map[string]any{"journal_drafts": []any{
			map[string]any{"key": "a", "journal_id": uuid.NewString(), "debit_account_id": uuid.NewString(), "credit_account_id": uuid.NewString(), "amount_ratio": "0.6"},
			map[string]any{"key": "b", "journal_id": uuid.NewString(), "debit_account_id": uuid.NewString(), "credit_account_id": uuid.NewString(), "amount_ratio": "0.3"},
		}}),
	}}, "worker")
	if err != nil {
		t.Fatal(err)
	}
	event := mapTestDerivedEvent(t, company, releaseID, "100.00")
	decision := rules.Evaluation{Outcome: rules.OutcomeEligible, RuleID: "rule-1", RuleVersion: "1", KnowledgeReleaseID: releaseID.String(), MeasuredAmount: event.Amount}
	tenant := identity.TenantContext{TenantID: "tenant-a", CompanyID: company, LedgerID: "ledger-a", SourceSystem: "pos"}
	if _, err := service.MapDerivedMany(context.Background(), tenant, event, decision, routing.RouteJournalDraft); !errors.Is(err, ErrInvalidMapping) {
		t.Fatalf("invalid ratios error = %v, want ErrInvalidMapping", err)
	}
	decision.KnowledgeReleaseID = uuid.NewString()
	if _, err := service.MapDerivedMany(context.Background(), tenant, event, decision, routing.RouteJournalDraft); !errors.Is(err, ErrInvalidMapping) {
		t.Fatalf("release mismatch error = %v, want ErrInvalidMapping", err)
	}
}

func mustJSON(t *testing.T, value any) json.RawMessage {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func mapTestDerivedEvent(t *testing.T, company, release uuid.UUID, amount string) contracts.DerivedFinancialEvent {
	t.Helper()
	money, err := contracts.NewMoney(decimal.RequireFromString(amount), "SAR")
	if err != nil {
		t.Fatal(err)
	}
	return contracts.DerivedFinancialEvent{
		DerivedEventID: "d-map", ParentEventID: "p-map", ParentIdempotencyKey: "idem-map",
		SubIdempotencyKey: contracts.ComputeSubIdempotencyKey("idem-map", "SALE_REVENUE", "line-1", "REVENUE", "NET"),
		TenantID:          "tenant-a", CompanyID: company.String(), FinancialEventCode: "SALE_REVENUE",
		SourceLineKey: "line-1", SemanticTargetKey: "REVENUE", BusinessDiscriminator: "NET",
		RuleID: "rule-1", RuleVersion: "1", KnowledgeReleaseID: release.String(),
		EventDictionaryVersion: "ed1", DataDictionaryVersion: "dd1", ContractSchemaVersion: "cs1",
		DerivationDecisionID: "decision-map", Status: contracts.DerivedStatusPending,
		Currency: "SAR", Amount: money, OccurredAt: time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC),
		EffectiveAt: time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC),
	}
}

type testFXProvider struct {
	rate decimal.Decimal
}

func (p testFXProvider) ResolveRate(_ context.Context, _, _ string, effectiveAt time.Time, source string) (ExchangeRateQuote, error) {
	if p.rate.IsZero() || p.rate.IsNegative() {
		return ExchangeRateQuote{}, ErrInvalidExchangeRate
	}
	if source == "" {
		source = "TEST_SPOT"
	}
	return ExchangeRateQuote{Rate: p.rate, Source: source, QuotedAt: effectiveAt}, nil
}

func TestMapDerivedConvertsUSDtoSAR(t *testing.T) {
	company := uuid.New()
	releaseID := uuid.New()
	store := derivedMappingStore{derived: DerivedMapping{
		ID: uuid.New(), MappingID: "fx-usd-sar", Version: "1", FinancialEventCode: "SALE_REVENUE",
		FunctionalCurrency: "SAR", ExchangeRateSource: "CENTRAL_BANK_SPOT",
		KnowledgeReleaseID: releaseID, EffectiveFrom: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		JournalTemplate: mustJSON(t, map[string]any{"journal_id": uuid.NewString(), "debit_account_id": uuid.NewString(), "credit_account_id": uuid.NewString()}),
	}}
	service, err := NewServiceWithFXProvider(store, "worker", testFXProvider{rate: decimal.RequireFromString("3.7500")})
	if err != nil {
		t.Fatal(err)
	}
	event := mapTestDerivedEvent(t, company, releaseID, "100.00")
	event.Currency = "USD"
	event.Amount, _ = contracts.NewMoney(decimal.RequireFromString("100.00"), "USD")
	decision := rules.Evaluation{Outcome: rules.OutcomeEligible, RuleID: "rule-1", RuleVersion: "1", KnowledgeReleaseID: releaseID.String(), MeasuredAmount: event.Amount}
	result, err := service.MapDerived(context.Background(), identity.TenantContext{TenantID: "tenant-a", CompanyID: company, LedgerID: "ledger-a", SourceSystem: "pos"}, event, decision, routing.RouteJournalDraft)
	if err != nil {
		t.Fatal(err)
	}
	if result.Command.TransactionCurrency != "USD" || result.Command.FunctionalCurrency != "SAR" ||
		!result.Command.ExchangeRate.Equal(decimal.RequireFromString("3.7500")) ||
		result.Command.ExchangeRateSource != "CENTRAL_BANK_SPOT" {
		t.Fatalf("unexpected FX command provenance: %#v", result.Command)
	}
	var debit, credit decimal.Decimal
	for _, line := range result.Command.Lines {
		debit = debit.Add(line.FunctionalDebit)
		credit = credit.Add(line.FunctionalCredit)
	}
	if !debit.Equal(decimal.RequireFromString("375.00")) || !debit.Equal(credit) {
		t.Fatalf("USD/SAR balance debit=%s credit=%s", debit, credit)
	}
}

func TestMapDerivedConvertsJPYtoBHD(t *testing.T) {
	company := uuid.New()
	releaseID := uuid.New()
	store := derivedMappingStore{derived: DerivedMapping{
		ID: uuid.New(), MappingID: "fx-jpy-bhd", Version: "1", FinancialEventCode: "SALE_REVENUE",
		FunctionalCurrency: "BHD", ExchangeRateSource: "CENTRAL_BANK_SPOT",
		KnowledgeReleaseID: releaseID, EffectiveFrom: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		JournalTemplate: mustJSON(t, map[string]any{"journal_id": uuid.NewString(), "debit_account_id": uuid.NewString(), "credit_account_id": uuid.NewString()}),
	}}
	service, err := NewServiceWithFXProvider(store, "worker", testFXProvider{rate: decimal.RequireFromString("0.0036")})
	if err != nil {
		t.Fatal(err)
	}
	event := mapTestDerivedEvent(t, company, releaseID, "100")
	event.Currency = "JPY"
	event.Amount, _ = contracts.NewMoney(decimal.RequireFromString("100"), "JPY")
	decision := rules.Evaluation{Outcome: rules.OutcomeEligible, RuleID: "rule-1", RuleVersion: "1", KnowledgeReleaseID: releaseID.String(), MeasuredAmount: event.Amount}
	result, err := service.MapDerived(context.Background(), identity.TenantContext{TenantID: "tenant-a", CompanyID: company, LedgerID: "ledger-a", SourceSystem: "pos"}, event, decision, routing.RouteJournalDraft)
	if err != nil {
		t.Fatal(err)
	}
	var debit, credit decimal.Decimal
	for _, line := range result.Command.Lines {
		debit = debit.Add(line.FunctionalDebit)
		credit = credit.Add(line.FunctionalCredit)
	}
	if !debit.Equal(decimal.RequireFromString("0.360")) || !debit.Equal(credit) {
		t.Fatalf("JPY/BHD balance debit=%s credit=%s", debit, credit)
	}
}

func TestMapDerivedRejectsNonEligibleDecision(t *testing.T) {
	service, _ := NewService(derivedMappingStore{derived: DerivedMapping{ID: uuid.New(), MappingID: "m", Version: "1", FinancialEventCode: "SALE_REVENUE", FunctionalCurrency: "SAR", JournalTemplate: json.RawMessage(`{"journal_id":"` + uuid.NewString() + `","debit_account_id":"` + uuid.NewString() + `","credit_account_id":"` + uuid.NewString() + `"}`), EffectiveFrom: time.Unix(0, 0)}}, "worker")
	amount, _ := contracts.NewMoney(decimal.RequireFromString("1.00"), "SAR")
	event := contracts.DerivedFinancialEvent{DerivedEventID: "d1", ParentEventID: "p1", ParentIdempotencyKey: "idem", SubIdempotencyKey: contracts.ComputeSubIdempotencyKey("idem", "SALE_REVENUE", "line-1", "REVENUE", ""), TenantID: "tenant-a", CompanyID: uuid.NewString(), FinancialEventCode: "SALE_REVENUE", SourceLineKey: "line-1", SemanticTargetKey: "REVENUE", RuleID: "rule-1", RuleVersion: "1", KnowledgeReleaseID: uuid.NewString(), EventDictionaryVersion: "ed1", DataDictionaryVersion: "dd1", ContractSchemaVersion: "cs1", DerivationDecisionID: uuid.NewString(), Status: contracts.DerivedStatusPending, Currency: "SAR", Amount: amount, OccurredAt: time.Unix(1, 0).UTC(), EffectiveAt: time.Unix(1, 0).UTC()}
	_, err := service.MapDerived(context.Background(), identity.TenantContext{TenantID: "tenant-a", CompanyID: uuid.MustParse(event.CompanyID), LedgerID: "l", SourceSystem: "pos"}, event, rules.Evaluation{Outcome: rules.OutcomeDeferred, RuleID: "rule-1", RuleVersion: "1", MeasuredAmount: amount}, routing.RouteJournalDraft)
	if err == nil || !errors.Is(err, ErrDerivedNotPostable) {
		t.Fatalf("expected ErrDerivedNotPostable, got %v", err)
	}
}
