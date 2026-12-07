package e2e_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/normalization"
	"github.com/osmai4603-collab/accountant_integration/internal/routing"
	"github.com/osmai4603-collab/accountant_integration/internal/validation"
)

func TestSalesOrderToCashInMemorySequence(t *testing.T) {
	registry := normalization.NewDefaultRegistry()
	validator := validation.NewValidator()
	selector := routing.NewSelector()
	now := time.Now().UTC()

	payloads := []struct {
		eventType string
		payload   string
	}{
		{"sales.advance.received", `{"document_id":"ADV-1","customer_ref":"CUST-1","currency":"SAR","totals":{"subtotal":100,"discount":0,"tax":15,"total":115},"taxes":[{"tax_code":"VAT15","rate":0.15,"amount":15}]}`},
		{"sales.order.confirmed", `{"document_id":"SO-1","customer_ref":"CUST-1","currency":"SAR","lines":[{"item_ref":"SKU-1","quantity":1,"unit_price":100,"net_amount":100}],"totals":{"subtotal":100,"discount":0,"tax":15,"total":115},"taxes":[{"tax_code":"VAT15","rate":0.15,"amount":15}]}`},
		{"sales.delivery.completed", `{"document_id":"DN-1","order_id":"SO-1","customer_ref":"CUST-1","currency":"SAR","lines":[{"item_ref":"SKU-1","quantity":1,"unit_price":100,"net_amount":100}],"totals":{"subtotal":100,"discount":0,"tax":0,"total":100}}`},
		{"sales.invoice.posted", `{"document_id":"INV-1","order_id":"SO-1","customer_ref":"CUST-1","currency":"SAR","lines":[{"item_ref":"SKU-1","quantity":1,"unit_price":100,"net_amount":100}],"totals":{"subtotal":100,"discount":0,"tax":15,"total":115},"taxes":[{"tax_code":"VAT15","rate":0.15,"amount":15}]}`},
		{"sales.credit_note.issued", `{"document_id":"CN-1","original_invoice_id":"INV-1","customer_ref":"CUST-1","currency":"SAR","lines":[{"item_ref":"SKU-1","quantity":1,"unit_price":100,"net_amount":100}],"totals":{"subtotal":100,"discount":0,"tax":15,"total":115},"taxes":[{"tax_code":"VAT15","rate":0.15,"amount":15}]}`},
		{"sales.debit_note.issued", `{"document_id":"DBN-1","reference_document_id":"INV-1","customer_ref":"CUST-1","currency":"SAR","lines":[{"item_ref":"SKU-1","quantity":1,"unit_price":100,"net_amount":100}],"totals":{"subtotal":100,"discount":0,"tax":15,"total":115},"taxes":[{"tax_code":"VAT15","rate":0.15,"amount":15}]}`},
	}

	for _, tc := range payloads {
		t.Run(tc.eventType, func(t *testing.T) {
			envelope := contracts.EventEnvelope{
				EventID: "evt-" + tc.eventType, EventType: tc.eventType, SchemaVersion: "1.0",
				SourceSystem: "sales", SourceEventID: tc.eventType, CorrelationID: "corr-o2c",
				IdempotencyKey: "idem-" + tc.eventType, TenantID: "tenant-a",
				OccurredAt: now, EffectiveAt: now, Payload: json.RawMessage(tc.payload),
			}
			event, err := registry.Normalize(context.Background(), envelope)
			if err != nil {
				t.Fatalf("normalize: %v", err)
			}
			if report := validator.Validate(context.Background(), event); !report.Valid() {
				t.Fatalf("validate: %#v", report.Issues)
			}
			if route, err := selector.Select(context.Background(), event); err != nil || route != routing.RouteJournalDraft {
				t.Fatalf("route = %q, err = %v", route, err)
			}
		})
	}
}
