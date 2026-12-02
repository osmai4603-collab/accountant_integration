package validation

import (
	"context"
	"testing"

	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/shopspring/decimal"
)

func money(t *testing.T, amount, currency string) contracts.Money {
	t.Helper()
	value, err := contracts.NewMoney(decimal.RequireFromString(amount), currency)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func TestValidatorAggregatesArithmeticIssuesWithoutMutatingEvent(t *testing.T) {
	event := contracts.EconomicEvent{
		Envelope: contracts.EventEnvelope{EventID: "evt-1", EventType: "commerce.sale.completed"},
		Currency: "SAR",
		Lines:    []contracts.EconomicLine{{ItemRef: "sku-1", Quantity: decimal.NewFromInt(2), UnitPrice: money(t, "10.00", "SAR"), NetAmount: money(t, "19.00", "SAR")}},
		Taxes:    []contracts.TaxLine{{TaxCode: "VAT", Rate: decimal.RequireFromString("0.15"), Amount: money(t, "2.00", "SAR")}},
		Totals:   contracts.EventTotals{Subtotal: money(t, "21.00", "SAR"), Discount: money(t, "0.00", "SAR"), Tax: money(t, "3.00", "SAR"), Total: money(t, "25.00", "SAR")},
	}
	originalSubtotal := event.Totals.Subtotal
	report := NewValidator().Validate(context.Background(), event)
	if report.Valid() || len(report.Issues) < 3 {
		t.Fatalf("expected aggregated issues, got %#v", report)
	}
	if !event.Totals.Subtotal.Equals(originalSubtotal) {
		t.Fatal("validator mutated the event")
	}
}

func TestValidatorAcceptsBalancedSale(t *testing.T) {
	event := contracts.EconomicEvent{
		Envelope: contracts.EventEnvelope{EventID: "evt-1", EventType: "commerce.sale.completed"},
		Currency: "SAR",
		Lines:    []contracts.EconomicLine{{ItemRef: "sku-1", Quantity: decimal.NewFromInt(2), UnitPrice: money(t, "10.00", "SAR"), NetAmount: money(t, "20.00", "SAR")}},
		Taxes:    []contracts.TaxLine{{TaxCode: "VAT", Rate: decimal.RequireFromString("0.15"), Amount: money(t, "3.00", "SAR")}},
		Totals:   contracts.EventTotals{Subtotal: money(t, "20.00", "SAR"), Discount: money(t, "0.00", "SAR"), Tax: money(t, "3.00", "SAR"), Total: money(t, "23.00", "SAR")},
	}
	if report := NewValidator().Validate(context.Background(), event); !report.Valid() {
		t.Fatalf("balanced event rejected: %#v", report)
	}
}

func TestValidatorReportsSeveralStructuralErrors(t *testing.T) {
	report := NewValidator().Validate(context.Background(), contracts.EconomicEvent{})
	if len(report.Issues) < 5 {
		t.Fatalf("expected multiple issues, got %#v", report.Issues)
	}
}
