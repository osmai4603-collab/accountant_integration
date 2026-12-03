package derivation

import (
	"context"
	"errors"
	"fmt"
	"strings"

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
		setIDs := make(map[string]string)
		groupIdentities := make([]string, len(input.Derivatives))
		groupCount := make(map[string]struct{})
		legacyGroup := true
		for i := range input.Derivatives {
			spec := &input.Derivatives[i]
			if !spec.PostingPolicy.Valid() {
				return DerivationInput{}, fmt.Errorf("%w: posting policy is required", ErrInvalidDerivationInput)
			}
			groupKey := strings.TrimSpace(spec.PostingGroupKey)
			if groupKey == "" {
				groupKey = string(spec.PostingPolicy)
			} else {
				legacyGroup = false
			}
			identity := string(spec.PostingPolicy) + "\x00" + groupKey
			groupIdentities[i] = identity
			groupCount[identity] = struct{}{}
		}
		if legacyGroup && len(groupCount) == 1 {
			for _, identity := range groupIdentities {
				setIDs[identity] = ""
			}
		}
		for i, identity := range groupIdentities {
			setID, ok := setIDs[identity]
			if !ok {
				setID = uuid.NewSHA1(uuid.NameSpaceURL, []byte("ufis-posting-set-v2:"+event.Envelope.EventID+":"+identity)).String()
				setIDs[identity] = setID
			} else if setID == "" {
				setID = uuid.NewSHA1(uuid.NameSpaceURL, []byte("ufis-posting-set-v1:"+event.Envelope.EventID)).String()
				setIDs[identity] = setID
			}
			input.Derivatives[i].PostingSetID = setID
		}
	}
	return input, nil
}
