package orchestration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/derivation"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/gateway"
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
	lifecycle   LifecycleStore
	normalizer  normalization.Normalizer
	validator   validation.Validator
	identity    identity.IdentityResolver
	router      routing.RouteSelector
	planner     DerivationPlanner
	deriver     derivation.Deriver
	derivations UFISDerivationStore
	evaluator   rules.Evaluator
	ruleStore   UFISRuleStore
	mapper      mapping.DerivedMultiMapper
	posting     UFISPostingStore
	engine      gateway.EngineGateway
	reversal    gateway.ReversalGateway
	engineWait  time.Duration
	retryPolicy reliability.RetryPolicy
	retryBudget *reliability.RetryBudget
	circuit     *reliability.CircuitBreaker
}

func NewUFISProcessor(lifecycle LifecycleStore, normalizer normalization.Normalizer, validator validation.Validator,
	identityResolver identity.IdentityResolver, selector routing.RouteSelector, planner DerivationPlanner,
	deriver derivation.Deriver, derivationStore UFISDerivationStore, evaluator rules.Evaluator,
	ruleStore UFISRuleStore, mapper mapping.DerivedMultiMapper, postingStore UFISPostingStore,
	engine gateway.EngineGateway, reversal gateway.ReversalGateway, options UFISProcessorOptions) (*UFISProcessor, error) {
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
	return &UFISProcessor{lifecycle: lifecycle, normalizer: normalizer, validator: validator,
		identity: identityResolver, router: selector, planner: planner, deriver: deriver,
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
	canonical, err := p.normalizer.Normalize(ctx, item.Envelope)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return p.fail(ctx, item, "NORMALIZATION_FAILED", "normalization", err.Error())
	}
	report := p.validator.Validate(ctx, canonical)
	if store, ok := p.lifecycle.(CanonicalEventStore); ok {
		encoded := []byte("[]")
		if !report.Valid() {
			encoded, err = json.Marshal(report.Issues)
			if err != nil {
				return err
			}
		}
		if err := store.SaveCanonicalEvent(ctx, canonical, report.Valid(), encoded); err != nil {
			return err
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !report.Valid() {
		code := "VALIDATION_FAILED"
		if len(report.Issues) > 0 && report.Issues[0].Code != "" {
			code = report.Issues[0].Code
		}
		return p.fail(ctx, item, code, "validation", report.Detail)
	}
	companyID, err := uuid.Parse(item.Envelope.CompanyID)
	if err != nil {
		return p.fail(ctx, item, "INVALID_COMPANY_ID", "identity", "company_id is not a valid UUID")
	}
	tenant, err := p.identity.Resolve(ctx, item.Envelope.SourceSystem, item.Envelope.TenantID, companyID, item.Envelope.LedgerID)
	if err != nil {
		if errors.Is(err, identity.ErrUnauthorizedSourceBinding) {
			return p.fail(ctx, item, "UNAUTHORIZED_SOURCE_BINDING", "identity", "source binding is not authorized")
		}
		return err
	}
	route, err := p.router.Select(ctx, canonical)
	if err != nil {
		return p.fail(ctx, item, "UNSUPPORTED_PROCESSING_ROUTE", "routing", err.Error())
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
