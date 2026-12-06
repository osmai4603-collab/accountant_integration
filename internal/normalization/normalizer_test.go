package normalization

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
)

func TestSaleCompletedNormalizationUsesExactMoneyAndProvenance(t *testing.T) {
	registry := NewDefaultRegistry()
	envelope := contracts.EventEnvelope{
		EventID: "evt-1", EventType: "commerce.sale.completed", SchemaVersion: "1.0",
		SourceSystem: "pos", SourceEventID: "sale-1", EffectiveAt: time.Now(),
		Payload: []byte(`{"sale_id":"sale-1","currency":"SAR","lines":[{"item_ref":"sku-1","quantity":2,"unit":"each","unit_price":10.25,"net_amount":20.5}],"taxes":[{"tax_code":"VAT","rate":0.15,"amount":3}],"discounts":[{"amount":1}],"totals":{"subtotal":20.5,"discount":1,"tax":3,"total":22.5}}`),
	}
	event, err := registry.Normalize(context.Background(), envelope)
	if err != nil {
		t.Fatal(err)
	}
	if event.Envelope.EventID != envelope.EventID || len(event.Lines) != 1 || event.Lines[0].NetAmount.Amount().String() != "20.5" || event.Lines[0].NetAmount.Currency() != "SAR" {
		t.Fatalf("unexpected normalized event: %#v", event)
	}
	if len(event.Documents) != 1 || event.Documents[0].Number != "sale-1" {
		t.Fatalf("source provenance missing: %#v", event.Documents)
	}
}

func TestRegistryClassifiesMissingTransformerAndUnsupportedVersion(t *testing.T) {
	registry := NewDefaultRegistry()
	base := contracts.EventEnvelope{SourceSystem: "pos", EventType: "commerce.sale.completed", SchemaVersion: "9.0"}
	if _, err := registry.Normalize(context.Background(), base); !errors.Is(err, ErrUnsupportedContractVersion) {
		t.Fatalf("version error = %v", err)
	}
	base.EventType = "unknown.event"
	if _, err := registry.Normalize(context.Background(), base); !errors.Is(err, ErrMissingTransformer) {
		t.Fatalf("transformer error = %v", err)
	}
}

func TestDefaultRegistryNormalizesSectorEventTypes(t *testing.T) {
	tests := []struct {
		source, eventType string
	}{
		{"pos", "commerce.return.completed"},
		{"pos", "commerce.proforma.issued"},
		{"sales", "sales.order.confirmed"},
		{"sales", "sales.delivery.completed"},
		{"sales", "sales.invoice.posted"},
		{"sales", "sales.credit_note.issued"},
		{"sales", "sales.debit_note.issued"},
		{"sales", "sales.advance.received"},
		{"erp", "procurement.invoice.posted"},
		{"wms", "inventory.movement.posted"},
		{"mes", "manufacturing.order.completed"},
	}
	for _, tt := range tests {
		t.Run(tt.eventType, func(t *testing.T) {
			envelope := contracts.EventEnvelope{
				EventID: "evt-1", SourceSystem: tt.source, EventType: tt.eventType, SchemaVersion: "1.0",
				Payload: []byte(`{"document_id":"doc-1","currency":"SAR","supplier_ref":"supplier-1","lines":[{"item_ref":"sku-1","quantity":1,"unit_price":10,"net_amount":10}],"taxes":[],"discounts":[],"totals":{"subtotal":10,"discount":0,"tax":0,"total":10}}`),
			}
			event, err := NewDefaultRegistry().Normalize(context.Background(), envelope)
			if err != nil {
				t.Fatal(err)
			}
			if event.Envelope.EventType != tt.eventType || event.Currency != "SAR" ||
				len(event.Lines) != 1 || len(event.Documents) != 1 || event.Documents[0].Number != "doc-1" ||
				len(event.Parties) != 1 || event.Parties[0].Role != "supplier" {
				t.Fatalf("unexpected normalized event: %#v", event)
			}
		})
	}
}

func TestSectorTransformersRejectMissingFinancialFieldsAndUnsupportedVersions(t *testing.T) {
	registry := NewDefaultRegistry()
	envelope := contracts.EventEnvelope{SourceSystem: "erp", EventType: "procurement.invoice.posted", SchemaVersion: "1.0", Payload: []byte(`{"currency":"SAR"}`)}
	if _, err := registry.Normalize(context.Background(), envelope); err == nil {
		t.Fatal("expected missing lines and totals to be rejected")
	}
	envelope.SchemaVersion = "2.0"
	if _, err := registry.Normalize(context.Background(), envelope); !errors.Is(err, ErrUnsupportedContractVersion) {
		t.Fatalf("unsupported version error = %v", err)
	}
}
