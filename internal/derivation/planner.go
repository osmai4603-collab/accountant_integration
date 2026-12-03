package derivation

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
)

var ErrPlanNotFound = errors.New("derivation: no effective plan configured")

type PlanSource interface {
	EffectivePlan(ctx context.Context, event contracts.EconomicEvent) (DerivationInput, error)
}

// Planner resolves an effective-dated dictionary plan. It does not invent
// event codes, amounts, rules, or a posting policy when the source is empty.
type Planner struct{ source PlanSource }

func NewPlanner(source PlanSource) (*Planner, error) {
	if source == nil {
		return nil, errors.New("derivation: plan source is required")
	}
	return &Planner{source: source}, nil
}

func (p *Planner) Plan(ctx context.Context, event contracts.EconomicEvent) (DerivationInput, error) {
	if p == nil || p.source == nil {
		return DerivationInput{}, errors.New("derivation: planner is not configured")
	}
	input, err := p.source.EffectivePlan(ctx, event)
	if err != nil {
		return DerivationInput{}, err
	}
	if input.DecidedAt.IsZero() {
		input.DecidedAt = event.Envelope.ReceivedAt
	}
	if input.Rule.ID == "" || input.KnowledgeRelease.ID == "" {
		return DerivationInput{}, fmt.Errorf("%w: plan lacks pinned rule or knowledge release", ErrInvalidDerivationInput)
	}
	if len(input.Derivatives) > 0 {
		policy := input.Derivatives[0].PostingPolicy
		if !policy.Valid() {
			return DerivationInput{}, fmt.Errorf("%w: posting policy is required", ErrInvalidDerivationInput)
		}
		setID := uuid.NewSHA1(uuid.NameSpaceURL, []byte("ufis-posting-set-v1:"+event.Envelope.EventID)).String()
		for i := range input.Derivatives {
			if input.Derivatives[i].PostingPolicy != policy {
				return DerivationInput{}, fmt.Errorf("%w: one plan cannot mix posting policies", ErrInvalidDerivationInput)
			}
			input.Derivatives[i].PostingSetID = setID
		}
	}
	return input, nil
}
