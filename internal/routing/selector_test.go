package routing

import (
	"context"
	"errors"
	"testing"

	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
)

func TestSelectorRoutesSaleToJournalDraft(t *testing.T) {
	route, err := NewSelector().Select(context.Background(), contracts.EconomicEvent{Envelope: contracts.EventEnvelope{EventType: "commerce.sale.completed"}})
	if err != nil || route != RouteJournalDraft {
		t.Fatalf("route = %q, err = %v", route, err)
	}
	_, err = NewSelector().Select(context.Background(), contracts.EconomicEvent{Envelope: contracts.EventEnvelope{EventType: "unknown"}})
	if !errors.Is(err, ErrUnsupportedRoute) {
		t.Fatalf("error = %v, want unsupported route", err)
	}
}

func TestSelectorRoutesRegisteredSectorEvents(t *testing.T) {
	selector := NewSelector()
	for _, eventType := range []string{
		"commerce.return.completed",
		"commerce.proforma.issued",
		"sales.order.confirmed",
		"sales.delivery.completed",
		"sales.invoice.posted",
		"sales.credit_note.issued",
		"sales.debit_note.issued",
		"sales.advance.received",
	} {
		route, err := selector.Select(context.Background(), contracts.EconomicEvent{Envelope: contracts.EventEnvelope{EventType: eventType}})
		if err != nil || route != RouteJournalDraft {
			t.Errorf("%s route = %q, err = %v", eventType, route, err)
		}
	}
}

func TestSelectorRejectsDecommissionedSectorRoutes(t *testing.T) {
	selector := NewSelector()
	for _, eventType := range []string{
		"procurement.invoice.posted",
		"inventory.movement.posted",
		"manufacturing.order.completed",
	} {
		_, err := selector.Select(context.Background(), contracts.EconomicEvent{
			Envelope: contracts.EventEnvelope{EventType: eventType},
		})
		if !errors.Is(err, ErrUnsupportedRoute) {
			t.Errorf("%s route error = %v", eventType, err)
		}
	}
}

func TestSelectorSupportsConfiguredRouteTable(t *testing.T) {
	selector, err := NewSelectorWithRoutes(map[string]ProcessingRoute{"services.work.completed": RouteJournalDraft})
	if err != nil {
		t.Fatal(err)
	}
	route, err := selector.Select(context.Background(), contracts.EconomicEvent{Envelope: contracts.EventEnvelope{EventType: "services.work.completed"}})
	if err != nil || route != RouteJournalDraft {
		t.Fatalf("configured route = %q, err = %v", route, err)
	}
	if err := selector.RegisterRoute("services.invoice.issued", RouteJournalDraft); err != nil {
		t.Fatal(err)
	}
	if _, err := selector.Select(context.Background(), contracts.EconomicEvent{Envelope: contracts.EventEnvelope{EventType: "services.invoice.issued"}}); err != nil {
		t.Fatalf("registered route rejected: %v", err)
	}
}
