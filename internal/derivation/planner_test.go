package derivation

import (
	"context"
	"testing"

	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
)

type fixedPlanSource struct{ input DerivationInput }

func (s fixedPlanSource) EffectivePlan(context.Context, contracts.EconomicEvent) (DerivationInput, error) {
	return s.input, nil
}

func TestPlannerAssignsStableSeparateADQ07Groups(t *testing.T) {
	derivatives := saleDerivatives(t)[:3]
	derivatives[0].PostingPolicy = contracts.PostingPolicyAtomic
	derivatives[0].PostingGroupKey = "inventory"
	derivatives[1].PostingPolicy = contracts.PostingPolicyIndependent
	derivatives[1].PostingGroupKey = "fee"
	derivatives[2].PostingPolicy = contracts.PostingPolicyAtomic
	derivatives[2].PostingGroupKey = "inventory"
	planner, err := NewPlanner(fixedPlanSource{input: testInput(derivatives...)})
	if err != nil {
		t.Fatal(err)
	}
	first, err := planner.Plan(context.Background(), testParentEvent())
	if err != nil {
		t.Fatal(err)
	}
	second, err := planner.Plan(context.Background(), testParentEvent())
	if err != nil {
		t.Fatal(err)
	}
	if first.Derivatives[0].PostingSetID == first.Derivatives[1].PostingSetID ||
		first.Derivatives[0].PostingSetID != first.Derivatives[2].PostingSetID {
		t.Fatalf("ADQ-07 group assignment = %#v", []string{first.Derivatives[0].PostingSetID, first.Derivatives[1].PostingSetID, first.Derivatives[2].PostingSetID})
	}
	for i := range first.Derivatives {
		if first.Derivatives[i].PostingSetID != second.Derivatives[i].PostingSetID {
			t.Fatalf("group ID changed on replay at derivative %d", i)
		}
	}
}
