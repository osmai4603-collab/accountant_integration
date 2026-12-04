package normalization

import (
	"context"

	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
)

func normalizeReturnCompleted(ctx context.Context, envelope contracts.EventEnvelope) (contracts.EconomicEvent, error) {
	return normalizeFinancialPayload(ctx, envelope)
}

func normalizeProformaIssued(ctx context.Context, envelope contracts.EventEnvelope) (contracts.EconomicEvent, error) {
	return normalizeFinancialPayload(ctx, envelope)
}
