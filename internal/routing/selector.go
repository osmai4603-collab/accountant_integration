package routing

import (
	"context"
	"errors"
	"sync"

	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
)

var ErrUnsupportedRoute = errors.New("routing: unsupported processing route")

type ProcessingRoute string

const RouteJournalDraft ProcessingRoute = "JOURNAL_DRAFT"

type RouteSelector interface {
	Select(ctx context.Context, event contracts.EconomicEvent) (ProcessingRoute, error)
}

type Selector struct {
	mu     sync.RWMutex
	routes map[string]ProcessingRoute
}

func NewSelector() *Selector {
	routes := make(map[string]ProcessingRoute)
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
		"procurement.invoice.posted",
		"inventory.movement.posted",
		"manufacturing.order.completed",
	} {
		routes[eventType] = RouteJournalDraft
	}
	return &Selector{routes: routes}
}

func NewSelectorWithRoutes(routes map[string]ProcessingRoute) (*Selector, error) {
	selector := &Selector{routes: make(map[string]ProcessingRoute, len(routes))}
	for eventType, route := range routes {
		if eventType == "" || route == "" {
			return nil, errors.New("routing: event type and processing route are required")
		}
		selector.routes[eventType] = route
	}
	return selector, nil
}

func (s *Selector) RegisterRoute(eventType string, route ProcessingRoute) error {
	if s == nil || eventType == "" || route == "" {
		return errors.New("routing: event type and processing route are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.routes == nil {
		s.routes = make(map[string]ProcessingRoute)
	}
	s.routes[eventType] = route
	return nil
}

func (s *Selector) Select(ctx context.Context, event contracts.EconomicEvent) (ProcessingRoute, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if s == nil {
		return "", ErrUnsupportedRoute
	}
	s.mu.RLock()
	route, exists := s.routes[event.Envelope.EventType]
	s.mu.RUnlock()
	if !exists {
		return "", ErrUnsupportedRoute
	}
	return route, nil
}
