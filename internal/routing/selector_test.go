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
