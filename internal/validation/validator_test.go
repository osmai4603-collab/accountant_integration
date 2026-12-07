package validation

import (
	"context"
	"errors"
	"testing"
	"time"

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
	now := time.Now()
	event := contracts.EconomicEvent{
		Envelope: contracts.EventEnvelope{EventID: "evt-1", EventType: "commerce.sale.completed", OccurredAt: now, EffectiveAt: now},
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
	now := time.Now()
	event := contracts.EconomicEvent{
		Envelope: contracts.EventEnvelope{EventID: "evt-1", EventType: "commerce.sale.completed", OccurredAt: now, EffectiveAt: now},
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

func TestValidatorAcceptsRegisteredSectorEventAndRejectsUnknownType(t *testing.T) {
	now := time.Now()
	event := contracts.EconomicEvent{
		Envelope: contracts.EventEnvelope{EventID: "return-1", EventType: "commerce.return.completed", OccurredAt: now, EffectiveAt: now},
		Currency: "SAR",
		Lines:    []contracts.EconomicLine{{ItemRef: "sku-1", Quantity: decimal.NewFromInt(1), UnitPrice: money(t, "10.00", "SAR"), NetAmount: money(t, "10.00", "SAR")}},
		Totals:   contracts.EventTotals{Subtotal: money(t, "10.00", "SAR"), Discount: money(t, "0.00", "SAR"), Tax: money(t, "0.00", "SAR"), Total: money(t, "10.00", "SAR")},
	}
	validator := NewValidator()
	if report := validator.Validate(context.Background(), event); !report.Valid() {
		t.Fatalf("registered return rejected: %#v", report.Issues)
	}
	event.Envelope.EventType = "unknown.event"
	report := validator.Validate(context.Background(), event)
	if report.Valid() || report.Issues[0].Pointer != "/envelope/event_type" {
		t.Fatalf("unknown type should have an exact RFC 9457 pointer: %#v", report.Issues)
	}
}

func TestValidatorAcceptsEveryDefaultRegisteredEventType(t *testing.T) {
	now := time.Now()
	for _, eventType := range []string{
		"commerce.sale.completed",
		"commerce.return.completed",
		"commerce.proforma.issued",
		"sales.order.confirmed",
		"sales.delivery.completed",
		"sales.invoice.posted",
		"sales.credit_note.issued",
		"sales.debit_note.issued",
		"sales.advance.received",
	} {
		t.Run(eventType, func(t *testing.T) {
			event := contracts.EconomicEvent{
				Envelope: contracts.EventEnvelope{EventID: "evt-1", EventType: eventType, OccurredAt: now, EffectiveAt: now},
				Currency: "SAR",
				Lines:    []contracts.EconomicLine{{ItemRef: "item-1", Quantity: decimal.NewFromInt(1), UnitPrice: money(t, "10.00", "SAR"), NetAmount: money(t, "10.00", "SAR")}},
				Totals:   contracts.EventTotals{Subtotal: money(t, "10.00", "SAR"), Discount: money(t, "0.00", "SAR"), Tax: money(t, "0.00", "SAR"), Total: money(t, "10.00", "SAR")},
			}
			if eventType == "sales.order.confirmed" || eventType == "sales.delivery.completed" || eventType == "sales.invoice.posted" ||
				eventType == "sales.credit_note.issued" || eventType == "sales.debit_note.issued" || eventType == "sales.advance.received" {
				event.Documents = []contracts.DocumentRef{{Type: "sales_document", Number: "doc-1"}}
				event.Parties = []contracts.PartyRef{{Role: "customer", Ref: "customer-1"}}
			}
			if report := NewValidator().Validate(context.Background(), event); !report.Valid() {
				t.Fatalf("registered event rejected: %#v", report.Issues)
			}
		})
	}
}

func TestValidatorRequiresEnvelopeTimestamps(t *testing.T) {
	report := NewValidator().Validate(context.Background(), contracts.EconomicEvent{
		Envelope: contracts.EventEnvelope{EventID: "evt-1", EventType: "commerce.sale.completed"},
	})
	pointers := make(map[string]bool)
	for _, issue := range report.Issues {
		pointers[issue.Pointer] = true
	}
	if !pointers["/envelope/occurred_at"] || !pointers["/envelope/effective_at"] {
		t.Fatalf("missing timestamp issues: %#v", report.Issues)
	}
}

func TestValidatorRejectsDecommissionedSectors(t *testing.T) {
	now := time.Now()
	validator := NewValidator()
	for _, eventType := range []string{
		"procurement.invoice.posted",
		"inventory.movement.posted",
		"manufacturing.order.completed",
	} {
		report := validator.Validate(context.Background(), contracts.EconomicEvent{
			Envelope: contracts.EventEnvelope{EventID: "evt-1", EventType: eventType, OccurredAt: now, EffectiveAt: now},
			Currency: "SAR",
		})
		if report.Status != 422 {
			t.Errorf("%s status = %d", eventType, report.Status)
		}
		foundUnsupported := false
		for _, issue := range report.Issues {
			if issue.Code == "UNSUPPORTED_EVENT_TYPE" {
				foundUnsupported = true
			}
		}
		if !foundUnsupported {
			t.Errorf("%s did not return unsupported event issue: %#v", eventType, report.Issues)
		}
	}
}

func TestValidatorRegistersAdditionalEventTypes(t *testing.T) {
	validator := NewValidator()
	if err := validator.RegisterEventType("services.work.completed", EventValidationPolicy{}); err != nil {
		t.Fatal(err)
	}
	// sales.advance.received allows header-only advance payments without line items.
	now := time.Now()
	advance := contracts.EconomicEvent{
		Envelope:  contracts.EventEnvelope{EventID: "evt-adv", EventType: "sales.advance.received", OccurredAt: now, EffectiveAt: now},
		Currency:  "SAR",
		Documents: []contracts.DocumentRef{{Type: "sales_advance", Number: "ADV-1"}},
		Parties:   []contracts.PartyRef{{Role: "customer", Ref: "customer-1"}},
		Totals:    contracts.EventTotals{Subtotal: money(t, "100.00", "SAR"), Discount: money(t, "0.00", "SAR"), Tax: money(t, "15.00", "SAR"), Total: money(t, "115.00", "SAR")},
		Taxes:     []contracts.TaxLine{{TaxCode: "VAT15", Rate: decimal.RequireFromString("0.15"), Amount: money(t, "15.00", "SAR")}},
	}
	if report := validator.Validate(context.Background(), advance); !report.Valid() {
		t.Fatalf("sales.advance.received without lines rejected: %#v", report.Issues)
	}
	if err := validator.RegisterEventType("services.work.completed", EventValidationPolicy{}); !errors.Is(err, ErrDuplicateEventType) {
		t.Fatalf("duplicate registration error = %v", err)
	}
}
