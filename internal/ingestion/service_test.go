package ingestion

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/osmai4603-collab/accountant_integration/internal/connectors"
	"github.com/osmai4603-collab/accountant_integration/internal/tracecontext"
)

type mockInboxStore struct {
	got InboxEvent
	err error
}

func TestServicePreservesOnlyValidW3CTraceparent(t *testing.T) {
	const valid = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	for _, test := range []struct {
		name        string
		traceparent string
		want        string
	}{
		{name: "valid", traceparent: valid, want: valid},
		{name: "invalid", traceparent: "not-a-traceparent"},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &mockInboxStore{}
			service, _ := NewService(store)
			body := []byte(`{"event_type":"commerce.sale.completed","schema_version":"1.0","tenant_id":"tenant-a","company_id":"550e8400-e29b-41d4-a716-446655440000","source_event_id":"sale-1","idempotency_key":"sale-1","occurred_at":"2026-12-02T11:00:00Z","effective_at":"2026-12-02T11:00:00Z","payload":{"currency":"SAR"}}`)
			_, err := service.Accept(context.Background(), connectors.RawInboundMessage{
				SourceSystem: "pos", Body: body, Traceparent: test.traceparent,
			}, "")
			if err != nil {
				t.Fatal(err)
			}
			got := store.got.Envelope.Metadata["traceparent"]
			if got != test.want {
				t.Fatalf("stored traceparent = %q, want %q", got, test.want)
			}
			if test.want != "" && !tracecontext.Valid(got) {
				t.Fatalf("stored traceparent %q is invalid", got)
			}
		})
	}
}

func (m *mockInboxStore) Save(_ context.Context, event InboxEvent) (SaveResult, error) {
	m.got = event
	if m.err != nil {
		return SaveResult{}, m.err
	}
	return SaveResult{EventID: event.Envelope.EventID, CorrelationID: event.Envelope.CorrelationID}, nil
}

func TestServiceAcceptPreservesExactBodyAndCreatesTraceIDs(t *testing.T) {
	store := &mockInboxStore{}
	service, err := NewService(store)
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC) }
	body := []byte(`{"event_type":"commerce.sale.completed","schema_version":"1.0","tenant_id":"tenant-a","company_id":"550e8400-e29b-41d4-a716-446655440000","source_event_id":"sale-1","idempotency_key":"sale-1","occurred_at":"2026-12-02T11:00:00Z","effective_at":"2026-12-02T11:00:00Z","payload":{"currency":"SAR"}}`)
	result, err := service.Accept(context.Background(), connectors.RawInboundMessage{SourceSystem: "pos", Body: body}, "")
	if err != nil {
		t.Fatal(err)
	}
	if result.EventID == "" || result.CorrelationID == "" || string(store.got.RawPayload) != string(body) {
		t.Fatalf("unexpected accepted event: %#v %#v", result, store.got)
	}
	if store.got.PayloadDigest == "" || store.got.Envelope.ReceivedAt.IsZero() {
		t.Fatalf("digest/received_at missing: %#v", store.got)
	}
}

func TestServiceRejectsMismatchedIdempotencyKeys(t *testing.T) {
	service, _ := NewService(&mockInboxStore{})
	body := []byte(`{"event_type":"commerce.sale.completed","schema_version":"1.0","tenant_id":"tenant-a","company_id":"550e8400-e29b-41d4-a716-446655440000","source_event_id":"sale-1","idempotency_key":"body-key","occurred_at":"2026-12-02T11:00:00Z","effective_at":"2026-12-02T11:00:00Z","payload":{}}`)
	_, err := service.Accept(context.Background(), connectors.RawInboundMessage{SourceSystem: "pos", Body: body}, "header-key")
	if !errors.Is(err, ErrInvalidInbound) {
		t.Fatalf("error = %v, want ErrInvalidInbound", err)
	}
}
