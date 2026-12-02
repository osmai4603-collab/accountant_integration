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
