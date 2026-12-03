package orchestration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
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
	EngineTimeout time.Duration
	RetryPolicy   reliability.RetryPolicy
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
	return &UFISProcessor{lifecycle: lifecycle, normalizer: normalizer, validator: validator,
		identity: identityResolver, router: selector, planner: planner, deriver: deriver,
		derivations: derivationStore, evaluator: evaluator, ruleStore: ruleStore,
		mapper: mapper, posting: postingStore, engine: engine, reversal: reversal,
		engineWait: options.EngineTimeout, retryPolicy: options.RetryPolicy}, nil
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

func (p *UFISProcessor) processMember(ctx context.Context, item *WorkItem, set *UFISPostingSet, member *UFISPostingMember, command ufisCommand) error {
	if member.Status == "PENDING" {
		parentTo := contracts.EventStatus("")
		if item.Status == contracts.StatusProcessing {
			parentTo = contracts.StatusSubmitted
		}
		if err := p.apply(ctx, item, set, UFISPostingMutation{CommandKey: member.CommandKey, MemberFrom: "PENDING", MemberTo: "SUBMITTED", SetTo: "SUBMITTING", ParentTo: parentTo}); err != nil {
			return err
		}
		member.Status = "SUBMITTED"
	}
	if member.Status == "SUBMITTED" || member.Status == "RECONCILIATION_REQUIRED" {
		lookupCtx, cancel := context.WithTimeout(ctx, p.engineWait)
		result, lookupErr := p.engine.GetStatus(lookupCtx, command.result.Command.CompanyID, command.result.Command.SourceSystem, command.result.Command.IdempotencyKey)
		cancel()
		if lookupErr == nil && result.Status != gateway.StatusInProgress {
			return p.applyCommandResult(ctx, item, set, member, command, "STATUS_LOOKUP", result, nil)
		}
		if lookupErr != nil && !errors.Is(lookupErr, gateway.ErrStatusNotFound) {
			return p.persistUnknown(ctx, item, set, member, command, "STATUS_LOOKUP", result, lookupErr)
		}
		if lookupErr == nil && result.Status == gateway.StatusInProgress {
			return p.persistUnknown(ctx, item, set, member, command, "STATUS_LOOKUP", result, errors.New("engine command is still in progress"))
		}
		// A durable not-found response is safe to retry with the identical engine key.
	}
	if member.Status == "SUBMITTED" || member.Status == "RECONCILIATION_REQUIRED" {
		submitCtx, cancel := context.WithTimeout(ctx, p.engineWait)
		result, submitErr := p.engine.Submit(submitCtx, command.result.Command)
		cancel()
		if result.Status == gateway.StatusPosted {
			return p.applyCommandResult(ctx, item, set, member, command, "SUBMIT", result, submitErr)
		}
		if submitErr != nil || result.Status == gateway.StatusInProgress || result.Status == "" {
			cause := submitErr
			if cause == nil {
				cause = errors.New("engine submission outcome is unknown")
			}
			return p.persistUnknown(ctx, item, set, member, command, "SUBMIT", result, cause)
		}
		return p.applyCommandResult(ctx, item, set, member, command, "SUBMIT", result, submitErr)
	}
	return nil
}

func (p *UFISProcessor) persistUnknown(ctx context.Context, item *WorkItem, set *UFISPostingSet, member *UFISPostingMember,
	command ufisCommand, operation string, result gateway.EngineResult, cause error) error {
	from := member.Status
	if from == "SUBMITTED" {
		mutation := UFISPostingMutation{CommandKey: member.CommandKey, MemberFrom: from, MemberTo: "RECONCILIATION_REQUIRED",
			SetTo: "RECONCILIATION_REQUIRED", ParentTo: contracts.StatusReconciliationRequired,
			Attempt: p.attempt(command, operation, "RECONCILIATION_REQUIRED", result, item)}
		if err := p.apply(ctx, item, set, mutation); err != nil {
			return err
		}
		member.Status = "RECONCILIATION_REQUIRED"
		return nil
	}
	mutation := UFISPostingMutation{SetTo: "RECONCILIATION_REQUIRED", ParentTo: contracts.StatusReconciliationRequired,
		Attempt: p.attempt(command, operation, "RECONCILIATION_REQUIRED", result, item)}
	if err := p.apply(ctx, item, set, mutation); err != nil {
		return err
	}
	_ = cause // Error messages are deliberately not persisted as they may include engine data.
	return nil
}

func (p *UFISProcessor) applyCommandResult(ctx context.Context, item *WorkItem, set *UFISPostingSet, member *UFISPostingMember,
	command ufisCommand, operation string, result gateway.EngineResult, submitErr error) error {
	from := member.Status
	if result.Status == gateway.StatusPosted {
		if from == "RECONCILIATION_REQUIRED" {
			// The status lookup confirmed the original command; no new submit occurs.
		}
		attempt := p.attempt(command, operation, "POSTED", result, item)
		if err := p.apply(ctx, item, set, UFISPostingMutation{CommandKey: member.CommandKey, MemberFrom: from, MemberTo: "POSTED",
			EngineEntryID: result.EntryID, SetTo: "SUBMITTING", Attempt: attempt}); err != nil {
			return err
		}
		member.Status, member.EngineEntryID = "POSTED", result.EntryID
		return nil
	}
	if result.Status == gateway.StatusRetryableFailure {
		at, err := p.retryPolicy.NextRetryAt(item.RetryAttempt+1, time.Now())
		if err != nil {
			return err
		}
		attempt := p.attempt(command, operation, "RETRYABLE_FAILURE", result, item)
		if err := p.apply(ctx, item, set, UFISPostingMutation{CommandKey: member.CommandKey, MemberFrom: from, MemberTo: "PENDING",
			SetTo: "PENDING", ParentTo: contracts.StatusRetryWait, NextRetryAt: at, Attempt: attempt}); err != nil {
			return err
		}
		member.Status = "PENDING"
		return nil
	}
	if result.Status == gateway.StatusEngineRejected {
		attempt := p.attempt(command, operation, "ENGINE_REJECTED", result, item)
		if err := p.apply(ctx, item, set, UFISPostingMutation{CommandKey: member.CommandKey, MemberFrom: from, MemberTo: "FAILED",
			SetTo: "SUBMITTING", FailureCode: nonEmpty(result.FailureCode, "ENGINE_REJECTED"), Attempt: attempt}); err != nil {
			return err
		}
		member.Status = "FAILED"
		return nil
	}
	if submitErr != nil {
		return p.persistUnknown(ctx, item, set, member, command, operation, result, submitErr)
	}
	return p.persistUnknown(ctx, item, set, member, command, operation, result, errors.New("engine result was not terminal"))
}

func (p *UFISProcessor) compensateSet(ctx context.Context, item *WorkItem, set *UFISPostingSet) error {
	if p.reversal == nil {
		return ErrAtomicCompensationUnavailable
	}
	if set.Status != "COMPENSATING" {
		if err := p.apply(ctx, item, set, UFISPostingMutation{SetTo: "COMPENSATING"}); err != nil {
			return err
		}
	}
	companyID, err := uuid.Parse(item.Envelope.CompanyID)
	if err != nil {
		return err
	}
	for i := range set.Members {
		member := &set.Members[i]
		switch member.Status {
		case "POSTED":
			if err := p.apply(ctx, item, set, UFISPostingMutation{CommandKey: member.CommandKey, MemberFrom: "POSTED", MemberTo: "COMPENSATION_PENDING", SetTo: "COMPENSATING"}); err != nil {
				return err
			}
			member.Status = "COMPENSATION_PENDING"
		case "COMPENSATION_PENDING":
		default:
			continue
		}
		result, reverseErr := p.reversal.ReverseEntry(ctx, companyID, member.EngineEntryID, "ADQ-07 atomic posting-set compensation")
		if reverseErr != nil || result.Status != gateway.StatusPosted {
			attempt := UFISPostingAttempt{ID: uuid.New(), DerivedEventID: &member.DerivedEventID, Operation: "COMPENSATE",
				IdempotencyKey: fmt.Sprintf("%s:compensate:%d", member.CommandKey, item.AttemptCount), EngineEntryID: result.EntryID,
				ResultStatus: "RECONCILIATION_REQUIRED", FailureCode: "COMPENSATION_RESULT_UNKNOWN", OccurredAt: time.Now().UTC()}
			if err := p.apply(ctx, item, set, UFISPostingMutation{SetTo: "RECONCILIATION_REQUIRED", ParentTo: contracts.StatusReconciliationRequired, Attempt: &attempt}); err != nil {
				return err
			}
			return nil
		}
		attempt := UFISPostingAttempt{ID: uuid.New(), DerivedEventID: &member.DerivedEventID, Operation: "COMPENSATE",
			IdempotencyKey: fmt.Sprintf("%s:compensate:%d", member.CommandKey, item.AttemptCount), EngineEntryID: result.EntryID,
			ResultStatus: "COMPENSATED", OccurredAt: time.Now().UTC()}
		if err := p.apply(ctx, item, set, UFISPostingMutation{CommandKey: member.CommandKey, MemberFrom: "COMPENSATION_PENDING",
			MemberTo: "COMPENSATED", EngineEntryID: result.EntryID, SetTo: "COMPENSATING", Attempt: &attempt}); err != nil {
			return err
		}
		member.Status, member.EngineEntryID = "COMPENSATED", result.EntryID
	}
	return p.apply(ctx, item, set, UFISPostingMutation{SetTo: "FAILED", FailureCode: "ATOMIC_GROUP_COMPENSATED", ReconcileParent: true})
}

func (p *UFISProcessor) apply(ctx context.Context, item *WorkItem, set *UFISPostingSet, mutation UFISPostingMutation) error {
	mutation.SetID = set.ID
	mutation.ExpectedSetVersion = set.Version
	commit, err := p.posting.Apply(ctx, *item, mutation)
	if err != nil {
		return err
	}
	item.Version = commit.ParentVersion
	item.Status = commit.ParentStatus
	set.Version = commit.SetVersion
	if mutation.SetTo != "" {
		set.Status = mutation.SetTo
	}
	for i := range set.Members {
		if set.Members[i].CommandKey != mutation.CommandKey || mutation.CommandKey == "" {
			continue
		}
		set.Members[i].Status = mutation.MemberTo
		if mutation.EngineEntryID != "" {
			set.Members[i].EngineEntryID = mutation.EngineEntryID
		}
	}
	return nil
}

func (p *UFISProcessor) attempt(command ufisCommand, operation, status string, result gateway.EngineResult, item *WorkItem) *UFISPostingAttempt {
	suffix := fmt.Sprintf("%s:%d:%d", strings.ToLower(operation), item.RetryAttempt, item.AttemptCount)
	return &UFISPostingAttempt{ID: uuid.New(), DerivedEventID: &command.derivedID, Operation: operation,
		IdempotencyKey: command.result.Command.IdempotencyKey + ":" + suffix, EngineEntryID: result.EntryID,
		ResultStatus: status, FailureCode: result.FailureCode, OccurredAt: time.Now().UTC()}
}

func (p *UFISProcessor) fail(ctx context.Context, item WorkItem, code, class, message string) error {
	_, err := p.lifecycle.Transition(ctx, EventTransition{EventID: item.Envelope.EventID, From: item.Status,
		To: contracts.StatusTerminalFailed, ExpectedVersion: item.Version, FencingToken: item.FencingToken,
		AttemptCount: item.AttemptCount, FailureCode: code, FailureClass: class, FailureMessage: message})
	return err
}

func (p *UFISProcessor) transition(ctx context.Context, item WorkItem, to contracts.EventStatus, code, class, message string) error {
	_, err := p.lifecycle.Transition(ctx, EventTransition{EventID: item.Envelope.EventID, From: item.Status, To: to,
		ExpectedVersion: item.Version, FencingToken: item.FencingToken, AttemptCount: item.AttemptCount,
		FailureCode: code, FailureClass: class, FailureMessage: message})
	return err
}

func ruleEvaluationContract(event contracts.DerivedFinancialEvent, evaluation rules.Evaluation) (contracts.RuleEvaluation, error) {
	if !evaluation.Outcome.Valid() || strings.TrimSpace(evaluation.RuleID) == "" || strings.TrimSpace(evaluation.RuleVersion) == "" ||
		strings.TrimSpace(evaluation.KnowledgeReleaseID) == "" || evaluation.RuleID != event.RuleID ||
		evaluation.RuleVersion != event.RuleVersion || evaluation.KnowledgeReleaseID != event.KnowledgeReleaseID {
		return contracts.RuleEvaluation{}, errors.New("orchestration: rule evaluator returned incomplete pinned evidence")
	}
	return contracts.RuleEvaluation{ID: uuid.NewSHA1(uuid.NameSpaceURL, []byte("ufis-rule-evaluation-v1:"+event.DerivedEventID)).String(),
		DerivedEventID: event.DerivedEventID, Outcome: string(evaluation.Outcome), ReasonCode: evaluation.ReasonCode,
		RuleID: evaluation.RuleID, RuleVersion: evaluation.RuleVersion, KnowledgeReleaseID: evaluation.KnowledgeReleaseID,
		EventDictionaryVersion: evaluation.EventDictionaryVersion, DataDictionaryVersion: evaluation.DataDictionaryVersion,
		FinancialRulesVersion: evaluation.FinancialRulesVersion, AccountingMappingVersion: evaluation.AccountingMappingVersion,
		ContractSchemaVersion: evaluation.ContractSchemaVersion, MeasuredAmount: evaluation.MeasuredAmount,
		EvaluatedAt: event.EffectiveAt.UTC()}, nil
}

func rulesEvaluationFromContract(event contracts.DerivedFinancialEvent, saved contracts.RuleEvaluation) (rules.Evaluation, error) {
	var evaluation rules.Evaluation
	evaluation.Outcome = rules.Outcome(saved.Outcome)
	if !evaluation.Outcome.Valid() || saved.RuleID == "" || saved.RuleVersion == "" || saved.KnowledgeReleaseID == "" ||
		saved.RuleID != event.RuleID || saved.RuleVersion != event.RuleVersion || saved.KnowledgeReleaseID != event.KnowledgeReleaseID {
		return rules.Evaluation{}, errors.New("orchestration: saved rule evaluation is incomplete")
	}
	evaluation.ReasonCode, evaluation.RuleID, evaluation.RuleVersion = saved.ReasonCode, saved.RuleID, saved.RuleVersion
	evaluation.KnowledgeReleaseID = saved.KnowledgeReleaseID
	evaluation.EventDictionaryVersion, evaluation.DataDictionaryVersion = saved.EventDictionaryVersion, saved.DataDictionaryVersion
	evaluation.FinancialRulesVersion, evaluation.AccountingMappingVersion = saved.FinancialRulesVersion, saved.AccountingMappingVersion
	evaluation.ContractSchemaVersion, evaluation.MeasuredAmount = saved.ContractSchemaVersion, saved.MeasuredAmount
	return evaluation, nil
}

func hasMemberStatus(members []UFISPostingMember, status string) bool {
	for _, member := range members {
		if member.Status == status {
			return true
		}
	}
	return false
}

func nonEmpty(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func clonePostingSet(set UFISPostingSet) UFISPostingSet {
	set.Members = append([]UFISPostingMember(nil), set.Members...)
	return set
}
