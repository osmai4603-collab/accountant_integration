package orchestration

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/derivation"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
	"github.com/osmai4603-collab/accountant_integration/internal/identity"
	"github.com/osmai4603-collab/accountant_integration/internal/mapping"
	"github.com/osmai4603-collab/accountant_integration/internal/normalization"
	"github.com/osmai4603-collab/accountant_integration/internal/reliability"
	"github.com/osmai4603-collab/accountant_integration/internal/routing"
	"github.com/osmai4603-collab/accountant_integration/internal/rules"
	"github.com/osmai4603-collab/accountant_integration/internal/validation"
)

var ErrAtomicCompensationUnavailable = errors.New("orchestration: ATOMIC posting requires engine reversal support")

type DerivationPlanner interface {
	Plan(ctx context.Context, event contracts.EconomicEvent) (derivation.DerivationInput, error)
}

type UFISProcessorOptions struct {
	EngineTimeout  time.Duration
	RetryPolicy    reliability.RetryPolicy
	RetryBudget    *reliability.RetryBudget
	CircuitBreaker *reliability.CircuitBreaker
}

// UFISProcessor drives the persisted P6 path. The legacy Processor remains the
// owner of claiming work and delegates here only for enabled or persisted UFIS
// events.
type UFISProcessor struct {
	lifecycle      LifecycleStore
	canonicalStore CanonicalEventStore
	normalizer     normalization.Normalizer
	validator      validation.Validator
	identity       identity.IdentityResolver
	router         routing.RouteSelector
	planner        DerivationPlanner
	deriver        derivation.Deriver
	derivations    UFISDerivationStore
	evaluator      rules.Evaluator
	ruleStore      UFISRuleStore
	mapper         mapping.DerivedMultiMapper
	posting        UFISPostingStore
	engine         port.EngineGateway
	reversal       port.ReversalGateway
	engineWait     time.Duration
	retryPolicy    reliability.RetryPolicy
	retryBudget    *reliability.RetryBudget
	circuit        *reliability.CircuitBreaker
}

func NewUFISProcessor(lifecycle LifecycleStore, normalizer normalization.Normalizer, validator validation.Validator,
	identityResolver identity.IdentityResolver, selector routing.RouteSelector, planner DerivationPlanner,
	deriver derivation.Deriver, derivationStore UFISDerivationStore, evaluator rules.Evaluator,
	ruleStore UFISRuleStore, mapper mapping.DerivedMultiMapper, postingStore UFISPostingStore,
	engine port.EngineGateway, reversal port.ReversalGateway, options UFISProcessorOptions) (*UFISProcessor, error) {
	if lifecycle == nil || normalizer == nil || validator == nil || identityResolver == nil || selector == nil ||
		planner == nil || deriver == nil || derivationStore == nil || evaluator == nil || ruleStore == nil ||
		mapper == nil || postingStore == nil || engine == nil {
		return nil, errors.New("orchestration: UFIS lifecycle and P6 ports are required")
	}
	if options.EngineTimeout <= 0 {
		options.EngineTimeout = 30 * time.Second
	}
	if options.RetryPolicy.MaxAttempts <= 0 {
		options.RetryPolicy = reliability.DefaultRetryPolicy()
	}
	if options.RetryBudget == nil {
		options.RetryBudget, _ = reliability.NewRetryBudget(100, time.Minute)
	}
	if options.CircuitBreaker == nil {
		options.CircuitBreaker, _ = reliability.NewCircuitBreaker(5, 30*time.Second)
	}
	var canonicalStore CanonicalEventStore
	if store, ok := lifecycle.(CanonicalEventStore); ok {
		canonicalStore = store
	}
	return &UFISProcessor{lifecycle: lifecycle, normalizer: normalizer, validator: validator,
		canonicalStore: canonicalStore,
		identity:       identityResolver, router: selector, planner: planner, deriver: deriver,
		derivations: derivationStore, evaluator: evaluator, ruleStore: ruleStore,
		mapper: mapper, posting: postingStore, engine: engine, reversal: reversal,
		engineWait: options.EngineTimeout, retryPolicy: options.RetryPolicy,
		retryBudget: options.RetryBudget, circuit: options.CircuitBreaker}, nil
}

// ShouldProcess first follows persisted ownership. The allowlist only selects
// new PROCESSING events, keeping the P2 path as the default compatibility mode.
func (p *UFISProcessor) ShouldProcess(ctx context.Context, item WorkItem, eventTypes map[string]struct{}) (bool, error) {
	if p == nil {
		return false, nil
	}
	owned, err := p.posting.HasParent(ctx, item.Envelope.EventID)
	if err != nil {
		return false, err
	}
	if owned {
		return true, nil
	}
	owned, err = p.derivations.HasParent(ctx, item.Envelope.EventID)
	if err != nil {
		return false, err
	}
	if owned {
		return true, nil
	}
	if item.Status != contracts.StatusProcessing {
		return false, nil
	}
	_, enabled := eventTypes[item.Envelope.EventType]
	return enabled, nil
}

func (p *UFISProcessor) ProcessClaimed(ctx context.Context, item WorkItem) error {
	if p == nil {
		return errors.New("orchestration: UFIS processor is not configured")
	}
	if item.Status != contracts.StatusProcessing && item.Status != contracts.StatusSubmitted &&
		item.Status != contracts.StatusPartiallyPosted && item.Status != contracts.StatusReconciliationRequired {
		return fmt.Errorf("orchestration: UFIS event %s has unsupported state %s", item.Envelope.EventID, item.Status)
	}
	canonical, tenant, route, handled, err := prepareClaimed(ctx, item, p.normalizer, p.validator, p.canonicalStore,
		p.identity, p.router, func(failCtx context.Context, failItem WorkItem, code, class, message string) error {
			return p.fail(failCtx, failItem, code, class, message)
		})
	if handled {
		return err
	}
	if err != nil {
		return err
	}
	result, hasDerivation, err := p.derivations.Load(ctx, item.Envelope.EventID)
	if err != nil {
		return err
	}
	if !hasDerivation {
		input, err := p.planner.Plan(ctx, canonical)
		if err != nil {
			return p.fail(ctx, item, "DERIVATION_PLAN_UNAVAILABLE", "planning", err.Error())
		}
		result, err = p.deriver.Derive(ctx, canonical, input)
		if err != nil {
			return p.fail(ctx, item, "DERIVATION_FAILED", "derivation", err.Error())
		}
		if err := p.derivations.Save(ctx, result); err != nil {
			return err
		}
	}
	if len(result.Events) == 0 {
		return p.transition(ctx, item, contracts.StatusNoFinancialImpact, "", "", "")
	}

	saved, err := p.ruleStore.LoadEvaluations(ctx, item.Envelope.EventID)
	if err != nil {
		return err
	}
	evaluations := make(map[string]rules.Evaluation, len(result.Events))
	allNotApplicable := true
	for _, event := range result.Events {
		persisted, exists := saved[event.DerivedEventID]
		if exists {
			evaluation, err := rulesEvaluationFromContract(event, persisted)
			if err != nil {
				return err
			}
			evaluations[event.DerivedEventID] = evaluation
		} else {
			evaluation, err := p.evaluator.Evaluate(ctx, event)
			if err != nil {
				return p.fail(ctx, item, "RULE_EVALUATION_FAILED", "rules", err.Error())
			}
			persisted, err := ruleEvaluationContract(event, evaluation)
			if err != nil {
				return err
			}
			if err := p.ruleStore.SaveEvaluationAndStatus(ctx, persisted); err != nil {
				return err
			}
			saved[event.DerivedEventID] = persisted
			evaluations[event.DerivedEventID] = evaluation
		}
		if evaluations[event.DerivedEventID].Outcome != rules.OutcomeNotApplicable {
			allNotApplicable = false
		}
	}
	if allNotApplicable {
		return p.transition(ctx, item, contracts.StatusNoFinancialImpact, "", "", "")
	}

	existingGroups, err := p.posting.GetByParent(ctx, item.Envelope.EventID)
	if err != nil {
		return err
	}
	groups, commandGroups, err := p.mapGroups(ctx, tenant, route, result.Events, evaluations, existingGroups)
	if err != nil {
		return p.fail(ctx, item, "DERIVED_MAPPING_FAILED", "mapping", err.Error())
	}
	if len(groups) == 0 {
		// DEFERRED children remain durable and claimable when their lease expires.
		return nil
	}
	persistedGroups := make([]UFISPostingSet, 0, len(groups))
	for _, set := range groups {
		if set.Policy == contracts.PostingPolicyAtomic && p.reversal == nil {
			return ErrAtomicCompensationUnavailable
		}
		persisted, parentVersion, err := p.posting.Ensure(ctx, item, set)
		if err != nil {
			return err
		}
		item.Version = parentVersion
		if item.FencingToken != persisted.FencingToken {
			return ErrStaleLease
		}
		persistedGroups = append(persistedGroups, persisted)
	}
	for i := range persistedGroups {
		persisted := &persistedGroups[i]
		for _, member := range persisted.Members {
			if member.Command.IdempotencyKey != "" {
				commandGroups[persisted.ID][member.CommandKey] = ufisCommand{derivedID: member.DerivedEventID, result: mapping.DerivedMappingResult{
					Command: member.Command, CommandKey: member.CommandKey, MappingID: member.MappingID,
					MappingVersion: member.MappingVersion, RuleID: member.RuleID, RuleVersion: member.RuleVersion,
					KnowledgeReleaseID: member.KnowledgeReleaseID}}
			}
		}
		if err := p.processSet(ctx, &item, persisted, commandGroups[persisted.ID]); err != nil {
			return err
		}
		if item.Status == contracts.StatusRetryWait || item.Status == contracts.StatusReconciliationRequired {
			return nil
		}
	}
	return nil
}
