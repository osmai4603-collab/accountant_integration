package sectors

import "testing"

func TestSectorRegistryParities(t *testing.T) {
	for _, sector := range All() {
		if sector.SectorID == "" {
			t.Fatal("sector ID is required")
		}
		for _, event := range sector.Events {
			if event.SourceSystem == "" || event.EventType == "" || event.SchemaVersion == "" || event.DocumentType == "" || event.UFISOutcome == "" {
				t.Fatalf("incomplete sector event definition: %#v", event)
			}
			if got, ok := LookupDocumentType(event.EventType); !ok || got != event.DocumentType {
				t.Fatalf("document type parity failed for %s", event.EventType)
			}
		}
	}
}

func TestSalesUFISPolicyMatrix(t *testing.T) {
	want := map[string]struct {
		outcome UFISOutcome
		posting string
	}{
		"sales.order.confirmed":    {UFISOutcomeNoImpact, ""},
		"sales.delivery.completed": {UFISOutcomeMultiple, "ATOMIC"},
		"sales.invoice.posted":     {UFISOutcomeMultiple, "ATOMIC"},
		"sales.credit_note.issued": {UFISOutcomeMultiple, "ATOMIC"},
		"sales.debit_note.issued":  {UFISOutcomeMultiple, "ATOMIC"},
		"sales.advance.received":   {UFISOutcomeMultiple, "ATOMIC"},
	}
	for eventType, expected := range want {
		event, ok := Lookup(eventType)
		if !ok {
			t.Fatalf("missing sales event %s", eventType)
		}
		if event.UFISOutcome != expected.outcome || event.PostingPolicy != expected.posting {
			t.Fatalf("%s UFIS policy = %s/%s; want %s/%s", eventType, event.UFISOutcome, event.PostingPolicy, expected.outcome, expected.posting)
		}
	}
}
