package orchestration

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/identity"
	"github.com/osmai4603-collab/accountant_integration/internal/mapping"
	"github.com/osmai4603-collab/accountant_integration/internal/routing"
	"github.com/osmai4603-collab/accountant_integration/internal/rules"
)

type ufisCommand struct {
	derivedID uuid.UUID
	result    mapping.DerivedMappingResult
}

func (p *UFISProcessor) mapGroups(ctx context.Context, tenant identity.TenantContext, route routing.ProcessingRoute,
	events []contracts.DerivedFinancialEvent, evaluations map[string]rules.Evaluation, existing []UFISPostingSet) ([]UFISPostingSet, map[uuid.UUID]map[string]ufisCommand, error) {
	sets := make(map[uuid.UUID]*UFISPostingSet)
	commands := make(map[uuid.UUID]map[string]ufisCommand)
	existingByID := make(map[uuid.UUID]UFISPostingSet, len(existing))
	for _, persisted := range existing {
		copy := clonePostingSet(persisted)
		sets[persisted.ID] = &copy
		existingByID[persisted.ID] = persisted
		commands[persisted.ID] = make(map[string]ufisCommand)
		for _, member := range persisted.Members {
			if member.Command.IdempotencyKey == "" {
				continue
			}
			commands[persisted.ID][member.CommandKey] = ufisCommand{derivedID: member.DerivedEventID, result: mapping.DerivedMappingResult{
				Command: member.Command, CommandKey: member.CommandKey, MappingID: member.MappingID, MappingVersion: member.MappingVersion,
				RuleID: member.RuleID, RuleVersion: member.RuleVersion, KnowledgeReleaseID: member.KnowledgeReleaseID}}
		}
	}
	for _, event := range events {
		evaluation := evaluations[event.DerivedEventID]
		setID, err := uuid.Parse(event.PostingSetID)
		if err != nil {
			return nil, nil, fmt.Errorf("derived event %s has no posting set: %w", event.DerivedEventID, err)
		}
		set := sets[setID]
		if set == nil {
			set = &UFISPostingSet{ID: setID, ParentEventID: event.ParentEventID, Policy: event.PostingPolicy, Status: "PENDING"}
			sets[setID] = set
			commands[setID] = make(map[string]ufisCommand)
		} else if set.Policy != event.PostingPolicy {
			return nil, nil, fmt.Errorf("posting set %s mixes ADQ-07 policies", setID)
		}
		if _, alreadyPersisted := existingByID[setID]; alreadyPersisted {
			continue // Commands and their mapping provenance are immutable replay evidence.
		}
		if evaluation.Outcome != rules.OutcomeEligible {
			status := string(evaluation.Outcome)
			set.Members = append(set.Members, UFISPostingMember{DerivedEventID: uuid.MustParse(event.DerivedEventID),
				CommandKey: "decision:" + event.DerivedEventID, Status: status})
			continue
		}
		mapped, err := p.mapper.MapDerivedMany(ctx, tenant, event, evaluation, route)
		if err != nil {
			return nil, nil, err
		}
		if len(mapped) == 0 {
			return nil, nil, fmt.Errorf("eligible derived event %s produced no journal commands", event.DerivedEventID)
		}
		for _, command := range mapped {
			key := strings.TrimSpace(command.CommandKey)
			if key == "" || key != command.Command.IdempotencyKey {
				return nil, nil, fmt.Errorf("derived mapping command lacks a stable matching idempotency key")
			}
			if _, exists := commands[setID][key]; exists {
				return nil, nil, fmt.Errorf("duplicate command key %q in posting set %s", key, setID)
			}
			derivedID := uuid.MustParse(event.DerivedEventID)
			commands[setID][key] = ufisCommand{derivedID: derivedID, result: command}
			set.Members = append(set.Members, UFISPostingMember{DerivedEventID: derivedID, CommandKey: key, Status: "PENDING",
				Command: command.Command, MappingID: command.MappingID, MappingVersion: command.MappingVersion,
				RuleID: command.RuleID, RuleVersion: command.RuleVersion, KnowledgeReleaseID: command.KnowledgeReleaseID})
		}
	}
	out := make([]UFISPostingSet, 0, len(sets))
	for _, set := range sets {
		out = append(out, *set)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID.String() < out[j].ID.String() })
	return out, commands, nil
}

func (p *UFISProcessor) processSet(ctx context.Context, item *WorkItem, set *UFISPostingSet, commands map[string]ufisCommand) error {
	if set.Policy == contracts.PostingPolicyAtomic && hasMemberStatus(set.Members, "DEFERRED") {
		return p.apply(ctx, item, set, UFISPostingMutation{SetTo: "PARTIALLY_POSTED", ReconcileParent: true})
	}
	for i := range set.Members {
		member := &set.Members[i]
		if member.Status == "DEFERRED" || member.Status == "NOT_APPLICABLE" || member.Status == "POSTED" ||
			member.Status == "COMPENSATED" || member.Status == "FAILED" {
			continue
		}
		command, ok := commands[member.CommandKey]
		if !ok {
			return fmt.Errorf("posting set %s contains command %q with no current mapping", set.ID, member.CommandKey)
		}
		if err := p.processMember(ctx, item, set, member, command); err != nil {
			return err
		}
		if member.Status == "RECONCILIATION_REQUIRED" || item.Status == contracts.StatusRetryWait {
			return nil
		}
	}
	if set.Policy == contracts.PostingPolicyAtomic && hasMemberStatus(set.Members, "FAILED") {
		return p.compensateSet(ctx, item, set)
	}
	if hasMemberStatus(set.Members, "RECONCILIATION_REQUIRED") || hasMemberStatus(set.Members, "COMPENSATION_PENDING") {
		return p.apply(ctx, item, set, UFISPostingMutation{SetTo: "RECONCILIATION_REQUIRED", ReconcileParent: true})
	}
	if hasMemberStatus(set.Members, "PENDING") || hasMemberStatus(set.Members, "SUBMITTED") {
		return nil
	}
	if set.Policy == contracts.PostingPolicyIndependent && hasMemberStatus(set.Members, "DEFERRED") {
		return p.apply(ctx, item, set, UFISPostingMutation{SetTo: "PARTIALLY_POSTED", ReconcileParent: true})
	}
	if set.Policy == contracts.PostingPolicyIndependent && hasMemberStatus(set.Members, "FAILED") {
		to := "FAILED"
		if hasMemberStatus(set.Members, "POSTED") {
			to = "PARTIALLY_POSTED"
		}
		return p.apply(ctx, item, set, UFISPostingMutation{SetTo: to, FailureCode: "DERIVED_COMMAND_FAILED", ReconcileParent: true})
	}
	return p.apply(ctx, item, set, UFISPostingMutation{SetTo: "POSTED", ReconcileParent: true})
}
