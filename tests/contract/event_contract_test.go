package contract

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/normalization"
	"github.com/shopspring/decimal"
)

func TestEventEnvelopeJSONContract(t *testing.T) {
	occurredAt := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	effectiveAt := time.Date(2026, 6, 16, 0, 0, 0, 0, time.UTC)
	receivedAt := time.Date(2026, 6, 15, 12, 0, 5, 0, time.UTC)
	envelope := contracts.EventEnvelope{
		EventID: "event-1", EventType: "commerce.sale.completed", SchemaVersion: "1.0",
		TenantID: "tenant-a", CompanyID: "550e8400-e29b-41d4-a716-446655440000", LedgerID: "primary",
		SourceSystem: "pos", SourceEventID: "sale-1",
		CorrelationID: "corr-1", IdempotencyKey: "idem-1",
		OccurredAt: occurredAt, EffectiveAt: effectiveAt, ReceivedAt: receivedAt,
		Payload:  json.RawMessage(`{"currency":"SAR"}`),
		Metadata: map[string]string{"connector": "pos"},
	}

	encoded, err := json.Marshal(envelope)
	if err != nil {
		t.Fatalf("marshal EventEnvelope: %v", err)
	}
	for _, key := range []string{"event_id", "event_type", "schema_version", "tenant_id", "company_id",
		"ledger_id", "source_system", "source_event_id", "correlation_id", "idempotency_key",
		"occurred_at", "effective_at", "received_at", "payload", "metadata"} {
		if !strings.Contains(string(encoded), `"`+key+`"`) {
			t.Fatalf("EventEnvelope JSON is missing %q: %s", key, encoded)
		}
	}

	var decoded contracts.EventEnvelope
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("unmarshal EventEnvelope: %v", err)
	}
	if decoded.EventID != envelope.EventID || decoded.EventType != envelope.EventType ||
		decoded.SchemaVersion != envelope.SchemaVersion || decoded.TenantID != envelope.TenantID ||
		decoded.CompanyID != envelope.CompanyID || decoded.LedgerID != envelope.LedgerID ||
		decoded.SourceSystem != envelope.SourceSystem || decoded.SourceEventID != envelope.SourceEventID ||
		decoded.CorrelationID != envelope.CorrelationID || decoded.IdempotencyKey != envelope.IdempotencyKey {
		t.Fatalf("EventEnvelope identity fields changed across JSON: %#v", decoded)
	}
	if !decoded.OccurredAt.Equal(envelope.OccurredAt) || !decoded.EffectiveAt.Equal(envelope.EffectiveAt) ||
		!decoded.ReceivedAt.Equal(envelope.ReceivedAt) {
		t.Fatalf("EventEnvelope timestamps changed across JSON: %#v", decoded)
	}
	if !reflect.DeepEqual(decoded.Metadata, envelope.Metadata) {
		t.Fatalf("EventEnvelope metadata changed across JSON: %#v", decoded.Metadata)
	}
	var payload map[string]string
	if err := json.Unmarshal(decoded.Payload, &payload); err != nil || payload["currency"] != "SAR" {
		t.Fatalf("EventEnvelope payload changed across JSON: %s (%v)", decoded.Payload, err)
	}
}

func TestEventEnvelopeMetadataIsOmittedWhenEmpty(t *testing.T) {
	envelope := contracts.EventEnvelope{EventID: "event-1", EventType: "commerce.sale.completed"}
	encoded, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), `"metadata"`) {
		t.Fatalf("empty metadata should be omitted: %s", encoded)
	}
}

func TestEconomicEventJSONContractPreservesExactMoney(t *testing.T) {
	envelope := contracts.EventEnvelope{
		EventID: "event-1", EventType: "commerce.sale.completed", SchemaVersion: "1.0",
		TenantID: "tenant-a", CompanyID: "550e8400-e29b-41d4-a716-446655440000", LedgerID: "primary",
		SourceSystem: "pos", SourceEventID: "sale-1", CorrelationID: "corr-1", IdempotencyKey: "idem-1",
		OccurredAt:  time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC),
		EffectiveAt: time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC),
		Payload: json.RawMessage(`{
			"sale_id":"sale-1","currency":"SAR",
			"lines":[{"line_id":"1","item_ref":"sku-1","quantity":2,"unit":"each","unit_price":10.25,"net_amount":20.50}],
			"taxes":[{"tax_code":"VAT","rate":0.15,"amount":3.00}],
			"discounts":[{"reason":"promo","amount":1.00}],
			"totals":{"subtotal":20.50,"discount":1.00,"tax":3.00,"total":22.50}
		}`),
	}
	event, err := normalization.NewDefaultRegistry().Normalize(context.Background(), envelope)
	if err != nil {
		t.Fatalf("normalize sale event: %v", err)
	}

	encoded, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("marshal EconomicEvent: %v", err)
	}
	for _, key := range []string{"envelope", "lines", "currency", "totals"} {
		if !strings.Contains(string(encoded), `"`+key+`"`) {
			t.Fatalf("EconomicEvent JSON is missing %q: %s", key, encoded)
		}
	}

	var decoded contracts.EconomicEvent
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("unmarshal EconomicEvent: %v", err)
	}
	if decoded.Envelope.EventID != envelope.EventID || decoded.Currency != "SAR" {
		t.Fatalf("EconomicEvent identity changed across JSON: %#v", decoded)
	}
	if len(decoded.Lines) != 1 || !decoded.Lines[0].NetAmount.Amount().Equal(decimal.RequireFromString("20.50")) ||
		decoded.Lines[0].NetAmount.Currency() != "SAR" {
		t.Fatalf("EconomicEvent line money changed across JSON: %#v", decoded.Lines)
	}
	if !decoded.Totals.Total.Amount().Equal(decimal.RequireFromString("22.50")) || decoded.Totals.Total.Currency() != "SAR" {
		t.Fatalf("EconomicEvent totals changed across JSON: %#v", decoded.Totals)
	}
	if len(decoded.Documents) != 1 || decoded.Documents[0].Type != "sale" || decoded.Documents[0].Number != "sale-1" {
		t.Fatalf("EconomicEvent provenance changed across JSON: %#v", decoded.Documents)
	}
	if len(decoded.Taxes) != 1 || len(decoded.Discounts) != 1 {
		t.Fatalf("EconomicEvent tax/discount lines changed across JSON: %#v %#v", decoded.Taxes, decoded.Discounts)
	}
}

func TestAllRegisteredUFISEventTypesNormalizeThroughDefaultAdapter(t *testing.T) {
	tests := []struct {
		sourceSystem string
		eventType    string
		documentType string
	}{
		{sourceSystem: "pos", eventType: "commerce.sale.completed", documentType: "sale"},
		{sourceSystem: "pos", eventType: "commerce.return.completed", documentType: "return"},
		{sourceSystem: "pos", eventType: "commerce.proforma.issued", documentType: "proforma"},
		{sourceSystem: "sales", eventType: "sales.order.confirmed", documentType: "sales_order"},
		{sourceSystem: "sales", eventType: "sales.delivery.completed", documentType: "sales_delivery"},
		{sourceSystem: "sales", eventType: "sales.invoice.posted", documentType: "sales_invoice"},
		{sourceSystem: "sales", eventType: "sales.credit_note.issued", documentType: "sales_credit_note"},
		{sourceSystem: "sales", eventType: "sales.debit_note.issued", documentType: "sales_debit_note"},
		{sourceSystem: "sales", eventType: "sales.advance.received", documentType: "sales_advance"},
		{sourceSystem: "erp", eventType: "procurement.invoice.posted", documentType: "invoice"},
		{sourceSystem: "wms", eventType: "inventory.movement.posted", documentType: "inventory_movement"},
		{sourceSystem: "mes", eventType: "manufacturing.order.completed", documentType: "manufacturing_order"},
	}
	registry := normalization.NewDefaultRegistry()
	for _, tt := range tests {
		t.Run(tt.eventType, func(t *testing.T) {
			envelope := contracts.EventEnvelope{
				EventID: "event-" + tt.eventType, EventType: tt.eventType, SchemaVersion: "1.0",
				TenantID: "tenant-a", CompanyID: "550e8400-e29b-41d4-a716-446655440000", LedgerID: "primary",
				SourceSystem: tt.sourceSystem, SourceEventID: "source-1", CorrelationID: "corr-1",
				IdempotencyKey: "idem-" + tt.eventType,
				OccurredAt:     time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC),
				EffectiveAt:    time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC),
				Payload: json.RawMessage(`{
					"document_id":"doc-1","currency":"SAR","customer_ref":"customer-1","supplier_ref":"supplier-1",
					"dimensions":{"branch":"riyadh"},
					"lines":[{"line_id":"1","item_ref":"sku-1","quantity":1,"unit":"each","unit_price":10,"net_amount":10,
						"dimensions":{"cost_center":"cc-1"}}],
					"taxes":[{"tax_code":"VAT","rate":0.15,"amount":1.50}],
					"discounts":[{"reason":"promo","amount":0.50}],
					"totals":{"subtotal":10,"discount":0.50,"tax":1.50,"total":11}
				}`),
			}
			event, err := registry.Normalize(context.Background(), envelope)
			if err != nil {
				t.Fatalf("normalize %s: %v", tt.eventType, err)
			}
			if event.Envelope.EventType != tt.eventType || event.Envelope.SourceSystem != tt.sourceSystem ||
				event.Envelope.SchemaVersion != "1.0" || event.Envelope.IdempotencyKey != envelope.IdempotencyKey {
				t.Fatalf("normalized envelope changed: %#v", event.Envelope)
			}
			if event.Currency != "SAR" || len(event.Lines) != 1 || len(event.Documents) != 1 {
				t.Fatalf("normalized event is incomplete: %#v", event)
			}
			if event.Documents[0].Type != tt.documentType || event.Documents[0].Number != "doc-1" {
				t.Fatalf("document contract = %#v; want %s/doc-1", event.Documents[0], tt.documentType)
			}
			if len(event.Parties) != 2 || event.Parties[0].Role != "customer" || event.Parties[1].Role != "supplier" {
				t.Fatalf("party contract changed: %#v", event.Parties)
			}
			if event.Dimensions["branch"] != "riyadh" || event.Lines[0].Dimensions["cost_center"] != "cc-1" {
				t.Fatalf("dimensions contract changed: %#v %#v", event.Dimensions, event.Lines[0].Dimensions)
			}
			if len(event.Taxes) != 1 || len(event.Discounts) != 1 {
				t.Fatalf("tax/discount contract changed: %#v %#v", event.Taxes, event.Discounts)
			}
			if !event.Lines[0].NetAmount.Amount().Equal(decimal.NewFromInt(10)) ||
				event.Lines[0].NetAmount.Currency() != "SAR" {
				t.Fatalf("line money contract changed: %#v", event.Lines[0].NetAmount)
			}
			if !event.Totals.Total.Amount().Equal(decimal.NewFromInt(11)) || event.Totals.Total.Currency() != "SAR" {
				t.Fatalf("totals contract changed: %#v", event.Totals)
			}
		})
	}
}
