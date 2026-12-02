package mapping

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/identity"
	"github.com/osmai4603-collab/accountant_integration/internal/routing"
	"github.com/shopspring/decimal"
)

type mappingStore struct{ mapping Mapping }

func (s mappingStore) EffectiveMapping(context.Context, identity.TenantContext, string, time.Time) (Mapping, error) {
	return s.mapping, nil
}

func TestMapperPinsMappingAndBalancesDraft(t *testing.T) {
	company, journalID, cash, revenue, taxAccount := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	effectiveFrom := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	rules, _ := json.Marshal(map[string]any{
		"journal_id": journalID, "functional_currency": "SAR", "exchange_rate": "1",
		"cash_account_id": cash, "revenue_account_id": revenue,
		"tax_account_ids": map[string]string{"VAT": taxAccount.String()},
	})
	service, _ := NewService(mappingStore{mapping: Mapping{ID: uuid.New(), Version: 4, EffectiveFrom: effectiveFrom, Rules: rules}}, "worker")
	money := func(value string) contracts.Money {
		result, _ := contracts.NewMoney(decimal.RequireFromString(value), "SAR")
		return result
	}
	event := contracts.EconomicEvent{
		Envelope: contracts.EventEnvelope{EventID: "evt-1", EventType: "commerce.sale.completed", SourceSystem: "pos", SourceEventID: "sale-1", CorrelationID: "corr-1", IdempotencyKey: "idem-1", EffectiveAt: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)},
		Currency: "SAR", Lines: []contracts.EconomicLine{{NetAmount: money("20.00")}},
		Taxes:  []contracts.TaxLine{{TaxCode: "VAT", Amount: money("3.00")}},
		Totals: contracts.EventTotals{Subtotal: money("20.00"), Discount: money("0.00"), Tax: money("3.00"), Total: money("23.00")},
	}
	result, err := service.Map(context.Background(), identity.TenantContext{TenantID: "tenant-a", CompanyID: company, LedgerID: "ledger-a", SourceSystem: "pos"}, event, routing.RouteJournalDraft)
	if err != nil {
		t.Fatal(err)
	}
	if result.MappingVersion != 4 || len(result.Command.Lines) != 3 {
		t.Fatalf("mapping provenance or lines missing: %#v", result)
	}
	var debit, credit decimal.Decimal
	for _, line := range result.Command.Lines {
		debit = debit.Add(line.FunctionalDebit)
		credit = credit.Add(line.FunctionalCredit)
	}
	if !debit.Equal(credit) {
		t.Fatalf("draft is unbalanced: debit=%s credit=%s", debit, credit)
	}
}

func TestMappingEffectivityUsesClosedOpenInterval(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	mapping := Mapping{EffectiveFrom: start, EffectiveTo: &end}
	if !mapping.IsEffectiveAt(start) || !mapping.IsEffectiveAt(end.Add(-time.Nanosecond)) {
		t.Fatal("mapping should include effective_from and instants before effective_to")
	}
	if mapping.IsEffectiveAt(start.Add(-time.Nanosecond)) || mapping.IsEffectiveAt(end) {
		t.Fatal("mapping should exclude instants before effective_from and at/after effective_to")
	}
}
