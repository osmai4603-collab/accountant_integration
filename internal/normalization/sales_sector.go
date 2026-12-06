package normalization

import (
	"context"

	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
)

// normalizeSalesSectorEvent normalizes Omnichannel/B2B sales sector events
// into the canonical EconomicEvent contract using the shared financial mapper.
func normalizeSalesSectorEvent(ctx context.Context, envelope contracts.EventEnvelope) (contracts.EconomicEvent, error) {
	return normalizeFinancialPayload(ctx, envelope)
}
