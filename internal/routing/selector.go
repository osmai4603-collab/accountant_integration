package routing

import (
	"context"
	"errors"

	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
)

var ErrUnsupportedRoute = errors.New("routing: unsupported processing route")

type ProcessingRoute string

const RouteJournalDraft ProcessingRoute = "JOURNAL_DRAFT"

type RouteSelector interface {
	Select(ctx context.Context, event contracts.EconomicEvent) (ProcessingRoute, error)
}

type Selector struct{}

func NewSelector() *Selector { return &Selector{} }

func (*Selector) Select(ctx context.Context, event contracts.EconomicEvent) (ProcessingRoute, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if event.Envelope.EventType != "commerce.sale.completed" {
		return "", ErrUnsupportedRoute
	}
	return RouteJournalDraft, nil
}
