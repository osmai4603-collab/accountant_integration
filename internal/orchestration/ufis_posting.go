package orchestration

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
)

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
		if lookupErr == nil && result.Status != port.StatusInProgress {
			return p.applyCommandResult(ctx, item, set, member, command, "STATUS_LOOKUP", result, nil)
		}
		if lookupErr != nil && !errors.Is(lookupErr, port.ErrStatusNotFound) {
			return p.persistUnknown(ctx, item, set, member, command, "STATUS_LOOKUP", result, lookupErr)
		}
		if lookupErr == nil && result.Status == port.StatusInProgress {
			return p.persistUnknown(ctx, item, set, member, command, "STATUS_LOOKUP", result, errors.New("engine command is still in progress"))
		}
		// A durable not-found response is safe to retry with the identical engine key.
	}
	if member.Status == "SUBMITTED" || member.Status == "RECONCILIATION_REQUIRED" {
		if !p.circuit.Allow() {
			return p.scheduleCircuitRetry(ctx, item, set, member, command)
		}
		submitCtx, cancel := context.WithTimeout(ctx, p.engineWait)
		result, submitErr := p.engine.Submit(submitCtx, command.result.Command)
		cancel()
		if result.Status == port.StatusPosted {
			return p.applyCommandResult(ctx, item, set, member, command, "SUBMIT", result, submitErr)
		}
		if submitErr != nil || result.Status == port.StatusInProgress || result.Status == "" {
			p.circuit.ReleaseProbe()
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

func (p *UFISProcessor) scheduleCircuitRetry(ctx context.Context, item *WorkItem, set *UFISPostingSet, member *UFISPostingMember, command ufisCommand) error {
	code := "CIRCUIT_BREAKER_OPEN"
	if item.RetryAttempt+1 >= p.retryPolicy.MaxAttempts {
		code = "RETRY_ATTEMPTS_EXHAUSTED"
	} else if !p.retryBudget.TryAcquire(time.Now()) {
		code = "RETRY_BUDGET_EXHAUSTED"
	} else {
		at, err := p.retryPolicy.NextRetryAt(item.RetryAttempt+1, time.Now())
		if err != nil {
			return err
		}
		if err := p.apply(ctx, item, set, UFISPostingMutation{CommandKey: member.CommandKey, MemberFrom: member.Status,
			MemberTo: "PENDING", SetTo: "PENDING", ParentTo: contracts.StatusRetryWait, NextRetryAt: at}); err != nil {
			return err
		}
		member.Status = "PENDING"
		return nil
	}
	return p.failRetryAttempt(ctx, item, set, member, command, "SUBMIT", code, port.EngineResult{})
}

func (p *UFISProcessor) failRetryAttempt(ctx context.Context, item *WorkItem, set *UFISPostingSet, member *UFISPostingMember,
	command ufisCommand, operation, code string, result port.EngineResult) error {
	attempt := p.attempt(command, operation, code, result, item)
	if err := p.apply(ctx, item, set, UFISPostingMutation{CommandKey: member.CommandKey, MemberFrom: member.Status,
		MemberTo: "FAILED", SetTo: "SUBMITTING", FailureCode: code, Attempt: attempt}); err != nil {
		return err
	}
	member.Status = "FAILED"
	return nil
}

func (p *UFISProcessor) persistUnknown(ctx context.Context, item *WorkItem, set *UFISPostingSet, member *UFISPostingMember,
	command ufisCommand, operation string, result port.EngineResult, cause error) error {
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
	command ufisCommand, operation string, result port.EngineResult, submitErr error) error {
	from := member.Status
	if result.Status == port.StatusPosted {
		if operation == "SUBMIT" {
			p.circuit.RecordSuccess()
		}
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
	if result.Status == port.StatusRetryableFailure {
		if operation == "SUBMIT" {
			p.circuit.RecordFailure()
		}
		code := "RETRYABLE_FAILURE"
		exhausted := false
		if item.RetryAttempt+1 >= p.retryPolicy.MaxAttempts {
			code = "RETRY_ATTEMPTS_EXHAUSTED"
			exhausted = true
		} else if !p.retryBudget.TryAcquire(time.Now()) {
			code = "RETRY_BUDGET_EXHAUSTED"
			exhausted = true
		}
		if exhausted {
			return p.failRetryAttempt(ctx, item, set, member, command, operation, code, result)
		}
		attempt := p.attempt(command, operation, code, result, item)
		at, err := p.retryPolicy.NextRetryAt(item.RetryAttempt+1, time.Now())
		if err != nil {
			return err
		}
		if err := p.apply(ctx, item, set, UFISPostingMutation{CommandKey: member.CommandKey, MemberFrom: from, MemberTo: "PENDING",
			SetTo: "PENDING", ParentTo: contracts.StatusRetryWait, NextRetryAt: at, Attempt: attempt}); err != nil {
			return err
		}
		member.Status = "PENDING"
		return nil
	}
	if result.Status == port.StatusEngineRejected {
		if operation == "SUBMIT" {
			p.circuit.RecordSuccess()
		}
		attempt := p.attempt(command, operation, "ENGINE_REJECTED", result, item)
		if err := p.apply(ctx, item, set, UFISPostingMutation{CommandKey: member.CommandKey, MemberFrom: from, MemberTo: "FAILED",
			SetTo: "SUBMITTING", FailureCode: nonEmpty(result.FailureCode, "ENGINE_REJECTED"), Attempt: attempt}); err != nil {
			return err
		}
		member.Status = "FAILED"
		return nil
	}
	if operation == "SUBMIT" {
		p.circuit.ReleaseProbe()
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
		actorID := strings.TrimSpace(member.Command.ActorID)
		if actorID == "" {
			actorID = "accountant-integration-worker"
		}
		result, reverseErr := p.reversal.ReverseEntry(ctx, port.ReverseCommand{
			CompanyID: companyID,
			EntryID:   member.EngineEntryID,
			Reason:    "ADQ-07 atomic posting-set compensation",
			ActorID:   actorID,
			TenantID:  item.Envelope.TenantID,
		})
		if reverseErr != nil || result.Status != port.StatusPosted {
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

func (p *UFISProcessor) attempt(command ufisCommand, operation, status string, result port.EngineResult, item *WorkItem) *UFISPostingAttempt {
	suffix := fmt.Sprintf("%s:%d:%d", strings.ToLower(operation), item.RetryAttempt, item.AttemptCount)
	return &UFISPostingAttempt{ID: uuid.New(), DerivedEventID: &command.derivedID, Operation: operation,
		IdempotencyKey: command.result.Command.IdempotencyKey + ":" + suffix, EngineEntryID: result.EntryID,
		ResultStatus: status, FailureCode: result.FailureCode, OccurredAt: time.Now().UTC()}
}
