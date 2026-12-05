package orchestration

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/gateway"
	"github.com/osmai4603-collab/accountant_integration/internal/mapping"
)

func (p *Processor) resolveSubmitted(ctx context.Context, item WorkItem) error {
	return p.resolveAmbiguous(ctx, item, mapping.MappingResult{})
}

func (p *Processor) resolveAmbiguous(ctx context.Context, item WorkItem, mapped mapping.MappingResult) error {
	companyID, err := uuid.Parse(item.Envelope.CompanyID)
	if err != nil {
		return p.transition(ctx, item, contracts.StatusReconciliationRequired, "INVALID_COMPANY_ID", "reconciliation", "submitted event has invalid company ID", nil, mapped.MappingID, mapped.MappingVersion)
	}
	lookupCtx, cancel := context.WithTimeout(ctx, p.engineWait)
	result, lookupErr := p.engine.GetStatus(lookupCtx, companyID, item.Envelope.SourceSystem, item.Envelope.IdempotencyKey)
	cancel()
	if lookupErr != nil {
		p.circuit.ReleaseProbe()
		return p.transition(ctx, item, contracts.StatusReconciliationRequired, "ENGINE_STATUS_UNKNOWN", "reconciliation", "engine result could not be confirmed", nil, mapped.MappingID, mapped.MappingVersion)
	}
	if result.Status == gateway.StatusInProgress {
		p.circuit.ReleaseProbe()
		return p.transition(ctx, item, contracts.StatusReconciliationRequired, "ENGINE_SUBMISSION_IN_PROGRESS", "reconciliation", "engine submission is still in progress", &result, mapped.MappingID, mapped.MappingVersion)
	}
	return p.applyEngineResult(ctx, item, item.Status, item.Version, mapped, result)
}

func (p *Processor) recordSubmissionFailure(ctx context.Context, item WorkItem, version int64, mapped mapping.MappingResult, result gateway.EngineResult, submitErr error) error {
	if errors.Is(submitErr, context.DeadlineExceeded) || errors.Is(submitErr, context.Canceled) || result.Status == gateway.StatusInProgress {
		p.circuit.ReleaseProbe()
		reconciliationVersion, err := p.store.Transition(ctx, EventTransition{
			EventID: item.Envelope.EventID, From: contracts.StatusSubmitted,
			To: contracts.StatusReconciliationRequired, ExpectedVersion: version,
			FencingToken: item.FencingToken, AttemptCount: item.AttemptCount,
			FailureCode: "ENGINE_RESULT_UNKNOWN", FailureClass: "reconciliation",
			FailureMessage: "engine submission outcome is unknown",
			EngineResult:   &result, MappingID: mapped.MappingID,
			MappingVersion: mapped.MappingVersion,
		})
		if err != nil {
			return err
		}
		// Persist the ambiguous state before looking up the durable engine result.
		// A failed lookup leaves the event quarantined for later reconciliation;
		// a confirmed result can safely resolve it without resubmitting the entry.
		item.Status = contracts.StatusReconciliationRequired
		item.Version = reconciliationVersion
		return p.resolveAmbiguous(ctx, item, mapped)
	}
	return p.applyEngineResult(ctx, item, contracts.StatusSubmitted, version, mapped, result)
}

func (p *Processor) applyEngineResult(ctx context.Context, item WorkItem, from contracts.EventStatus, expectedVersion int64, mapped mapping.MappingResult, result gateway.EngineResult) error {
	switch result.Status {
	case gateway.StatusPosted:
		p.circuit.RecordSuccess()
		return p.transitionAtVersion(ctx, item, from, expectedVersion, contracts.StatusPosted, "", "", "", &result, mapped.MappingID, mapped.MappingVersion)
	case gateway.StatusRetryableFailure:
		p.circuit.RecordFailure()
		if item.RetryAttempt+1 >= p.retryPolicy.MaxAttempts {
			return p.transitionAtVersion(ctx, item, from, expectedVersion, contracts.StatusTerminalFailed, "RETRY_ATTEMPTS_EXHAUSTED", result.FailureClass, result.Message, &result, mapped.MappingID, mapped.MappingVersion)
		}
		return p.scheduleRetry(ctx, item, from, expectedVersion, mapped, result.FailureCode, result.FailureClass, result.Message)
	case gateway.StatusEngineRejected:
		p.circuit.RecordSuccess()
		return p.transitionAtVersion(ctx, item, from, expectedVersion, contracts.StatusEngineRejected, result.FailureCode, result.FailureClass, result.Message, &result, mapped.MappingID, mapped.MappingVersion)
	default:
		return p.transitionAtVersion(ctx, item, from, expectedVersion, contracts.StatusReconciliationRequired, "ENGINE_RESULT_UNKNOWN", "reconciliation", "engine did not return a confirmed terminal result", &result, mapped.MappingID, mapped.MappingVersion)
	}
}

func (p *Processor) scheduleRetry(ctx context.Context, item WorkItem, from contracts.EventStatus, version int64, mapped mapping.MappingResult, code, class, message string) error {
	if item.RetryAttempt+1 >= p.retryPolicy.MaxAttempts || !p.retryBudget.TryAcquire(time.Now()) {
		if item.RetryAttempt+1 >= p.retryPolicy.MaxAttempts {
			code = "RETRY_ATTEMPTS_EXHAUSTED"
		} else {
			code = "RETRY_BUDGET_EXHAUSTED"
		}
		return p.transitionAtVersion(ctx, item, from, version, contracts.StatusTerminalFailed, code, class, message, nil, mapped.MappingID, mapped.MappingVersion)
	}
	nextRetryAt, err := p.retryPolicy.NextRetryAt(item.RetryAttempt+1, time.Now())
	if err != nil {
		return err
	}
	_, err = p.store.Transition(ctx, EventTransition{
		EventID: item.Envelope.EventID, From: from, To: contracts.StatusRetryWait,
		ExpectedVersion: version, FencingToken: item.FencingToken, AttemptCount: item.AttemptCount,
		FailureCode: code, FailureClass: class, FailureMessage: message,
		MappingID: mapped.MappingID, MappingVersion: mapped.MappingVersion, NextRetryAt: nextRetryAt,
	})
	return err
}

func (p *Processor) fail(ctx context.Context, item WorkItem, to contracts.EventStatus, code, class, message string) error {
	return p.transition(ctx, item, to, code, class, message, nil, uuid.Nil, 0)
}

func (p *Processor) transition(ctx context.Context, item WorkItem, to contracts.EventStatus, code, class, message string, result *gateway.EngineResult, mappingID uuid.UUID, mappingVersion int) error {
	return p.transitionAtVersion(ctx, item, item.Status, item.Version, to, code, class, message, result, mappingID, mappingVersion)
}

func (p *Processor) transitionAtVersion(ctx context.Context, item WorkItem, from contracts.EventStatus, version int64, to contracts.EventStatus, code, class, message string, result *gateway.EngineResult, mappingID uuid.UUID, mappingVersion int) error {
	_, err := p.store.Transition(ctx, EventTransition{
		EventID: item.Envelope.EventID, From: from, To: to,
		ExpectedVersion: version, FencingToken: item.FencingToken,
		AttemptCount: item.AttemptCount, FailureCode: code,
		FailureClass: class, FailureMessage: message,
		EngineResult: result, MappingID: mappingID, MappingVersion: mappingVersion,
	})
	return err
}
