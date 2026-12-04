package orchestration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/gateway"
	"github.com/osmai4603-collab/accountant_integration/internal/identity"
	"github.com/osmai4603-collab/accountant_integration/internal/mapping"
	"github.com/osmai4603-collab/accountant_integration/internal/normalization"
	"github.com/osmai4603-collab/accountant_integration/internal/reliability"
	"github.com/osmai4603-collab/accountant_integration/internal/routing"
	"github.com/osmai4603-collab/accountant_integration/internal/tracecontext"
	"github.com/osmai4603-collab/accountant_integration/internal/validation"
)

var (
	ErrStaleLease = errors.New("orchestration: lease or compare-and-swap version is stale")
	ErrNoWork     = errors.New("orchestration: no event available")
)

type WorkItem struct {
	Envelope      contracts.EventEnvelope
	RawPayload    []byte
	PayloadDigest string
	OrderingKey   string
	Status        contracts.EventStatus
	Version       int64
	FencingToken  int64
	AttemptCount  int
	RetryAttempt  int
}

// CanonicalEventStore persists the validated economic representation for
// reconciliation without changing the lifecycle persistence port.
type CanonicalEventStore interface {
	SaveCanonicalEvent(ctx context.Context, event contracts.EconomicEvent, validationOK bool, validationErrors []byte) error
}

type LifecycleStore interface {
	ClaimNext(ctx context.Context, workerID string, lease time.Duration) (WorkItem, bool, error)
	Transition(ctx context.Context, transition EventTransition) (int64, error)
}

type EventTransition struct {
	EventID         string
	From            contracts.EventStatus
	To              contracts.EventStatus
	ExpectedVersion int64
	FencingToken    int64
	AttemptCount    int
	FailureCode     string
	FailureClass    string
	FailureMessage  string
	EngineResult    *gateway.EngineResult
	MappingID       uuid.UUID
	MappingVersion  int
	NextRetryAt     time.Time
}

type Processor struct {
	store          LifecycleStore
	normalizer     normalization.Normalizer
	validator      validation.Validator
	identity       identity.IdentityResolver
	router         routing.RouteSelector
	mapper         mapping.Mapper
	engine         gateway.EngineGateway
	workerID       string
	lease          time.Duration
	engineWait     time.Duration
	retryPolicy    reliability.RetryPolicy
	retryBudget    *reliability.RetryBudget
	circuit        *reliability.CircuitBreaker
	ufis           *UFISProcessor
	ufisEventTypes map[string]struct{}
}

type ProcessorOptions struct {
	WorkerID       string
	LeaseDuration  time.Duration
	EngineTimeout  time.Duration
	RetryPolicy    reliability.RetryPolicy
	RetryBudget    *reliability.RetryBudget
	CircuitBreaker *reliability.CircuitBreaker
	UFISProcessor  *UFISProcessor
	UFISEventTypes []string
}

type ReliabilitySnapshot struct {
	CircuitBreakerState string
	RetryBudgetUsed     int
	RetryBudgetLimit    int
}

func NewProcessor(store LifecycleStore, normalizer normalization.Normalizer, validator validation.Validator,
	identityResolver identity.IdentityResolver, selector routing.RouteSelector, mapper mapping.Mapper,
	engine gateway.EngineGateway, options ProcessorOptions) (*Processor, error) {
	if store == nil || normalizer == nil || validator == nil || identityResolver == nil || selector == nil || mapper == nil || engine == nil {
		return nil, errors.New("orchestration: all lifecycle processors and gateways are required")
	}
	if options.WorkerID == "" {
		options.WorkerID = uuid.NewString()
	}
	if options.LeaseDuration <= 0 {
		options.LeaseDuration = 2 * time.Minute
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
	return &Processor{
		store: store, normalizer: normalizer, validator: validator,
		identity: identityResolver, router: selector, mapper: mapper,
		engine: engine, workerID: options.WorkerID,
		lease: options.LeaseDuration, engineWait: options.EngineTimeout,
		retryPolicy: options.RetryPolicy, retryBudget: options.RetryBudget,
		circuit: options.CircuitBreaker,
		ufis:    options.UFISProcessor, ufisEventTypes: eventTypeSet(options.UFISEventTypes),
	}, nil
}

func eventTypeSet(values []string) map[string]struct{} {
	set := make(map[string]struct{}, len(values))
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			set[value] = struct{}{}
		}
	}
	return set
}

func (p *Processor) ReliabilitySnapshot() ReliabilitySnapshot {
	if p == nil {
		return ReliabilitySnapshot{}
	}
	used, limit := p.retryBudget.Snapshot(time.Now())
	return ReliabilitySnapshot{
		CircuitBreakerState: string(p.circuit.State()),
		RetryBudgetUsed:     used,
		RetryBudgetLimit:    limit,
	}
}

// ProcessOne claims and processes one durable inbox event. A false return
// means no eligible event was available.
func (p *Processor) ProcessOne(ctx context.Context) (bool, error) {
	item, ok, err := p.store.ClaimNext(ctx, p.workerID, p.lease)
	if err != nil || !ok {
		return ok, err
	}
	if traceparent := item.Envelope.Metadata["traceparent"]; tracecontext.Valid(traceparent) {
		ctx = tracecontext.WithTraceparent(ctx, traceparent)
	}
	if p.ufis != nil {
		useUFIS, err := p.ufis.ShouldProcess(ctx, item, p.ufisEventTypes)
		if err != nil {
			return true, err
		}
		if useUFIS {
			return true, p.ufis.ProcessClaimed(ctx, item)
		}
	}
	if item.Status == contracts.StatusSubmitted {
		return true, p.resolveSubmitted(ctx, item)
	}
	if item.Status != contracts.StatusProcessing {
		return true, fmt.Errorf("orchestration: claimed event %s in unexpected state %s", item.Envelope.EventID, item.Status)
	}

	canonical, err := p.normalizer.Normalize(ctx, item.Envelope)
	if err != nil {
		if ctx.Err() != nil {
			return true, ctx.Err()
		}
		return true, p.fail(ctx, item, contracts.StatusTerminalFailed, "NORMALIZATION_FAILED", "normalization", err.Error())
	}
	report := p.validator.Validate(ctx, canonical)
	if store, ok := p.store.(CanonicalEventStore); ok {
		validationErrors := []byte("[]")
		if !report.Valid() {
			var encodeErr error
			validationErrors, encodeErr = json.Marshal(report.Issues)
			if encodeErr != nil {
				return true, fmt.Errorf("orchestration: encode validation issues: %w", encodeErr)
			}
		}
		if err := store.SaveCanonicalEvent(ctx, canonical, report.Valid(), validationErrors); err != nil {
			return true, err
		}
	}
	if ctx.Err() != nil {
		return true, ctx.Err()
	}
	if !report.Valid() {
		code := "VALIDATION_FAILED"
		if len(report.Issues) > 0 && report.Issues[0].Code != "" {
			code = report.Issues[0].Code
		}
		return true, p.fail(ctx, item, contracts.StatusTerminalFailed, code, "validation", report.Detail)
	}
	companyID, err := uuid.Parse(item.Envelope.CompanyID)
	if err != nil {
		return true, p.fail(ctx, item, contracts.StatusTerminalFailed, "INVALID_COMPANY_ID", "identity", "company_id is not a valid UUID")
	}
	tenant, err := p.identity.Resolve(ctx, item.Envelope.SourceSystem, item.Envelope.TenantID, companyID, item.Envelope.LedgerID)
	if err != nil {
		if !errors.Is(err, identity.ErrUnauthorizedSourceBinding) {
			return true, err
		}
		return true, p.fail(ctx, item, contracts.StatusTerminalFailed, "UNAUTHORIZED_SOURCE_BINDING", "identity", "source binding is not authorized")
	}
	route, err := p.router.Select(ctx, canonical)
	if err != nil {
		return true, p.fail(ctx, item, contracts.StatusTerminalFailed, "UNSUPPORTED_PROCESSING_ROUTE", "routing", err.Error())
	}
	mapped, err := p.mapper.Map(ctx, tenant, canonical, route)
	if err != nil {
		return true, p.fail(ctx, item, contracts.StatusTerminalFailed, "MAPPING_FAILED", "mapping", err.Error())
	}
	if !p.circuit.Allow() {
		return true, p.scheduleRetry(ctx, item, contracts.StatusProcessing, item.Version, mapped, "CIRCUIT_BREAKER_OPEN", "retryable", "engine circuit breaker is open")
	}

	submittedVersion, err := p.store.Transition(ctx, EventTransition{
		EventID: item.Envelope.EventID, From: contracts.StatusProcessing,
		To: contracts.StatusSubmitted, ExpectedVersion: item.Version,
		FencingToken: item.FencingToken, AttemptCount: item.AttemptCount,
		MappingID: mapped.MappingID, MappingVersion: mapped.MappingVersion,
	})
	if err != nil {
		return true, err
	}
	engineCtx, cancel := context.WithTimeout(ctx, p.engineWait)
	result, submitErr := p.engine.Submit(engineCtx, mapped.Command)
	cancel()
	if submitErr != nil {
		return true, p.recordSubmissionFailure(ctx, item, submittedVersion, mapped, result, submitErr)
	}
	return true, p.applyEngineResult(ctx, item, contracts.StatusSubmitted, submittedVersion, mapped, result)
}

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
