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

// ClaimPolicy is an optional hint from orchestration to persistence for selecting work.
// Persistence may use it to include/exclude certain resume paths (e.g., UFIS).
type ClaimPolicy struct {
	AllowUFISResumeWhenPostedSetExists bool
}

type LifecycleStore interface {
	ClaimNext(ctx context.Context, workerID string, lease time.Duration, policy ClaimPolicy) (WorkItem, bool, error)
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
	EngineResult    *port.EngineResult
	MappingID       uuid.UUID
	MappingVersion  int
	NextRetryAt     time.Time
	// Side effect intents (Phase 3 ARCH-002). When set, persistence layer should
	// execute them inside the same transaction instead of inferring from To.
	RecordAttempt       bool
	RecordSubmission    bool
	RecordDeadLetter    bool
	EnqueueOutboxNotify bool
}

// UFISHandler is the internal seam that keeps Processor decoupled from the
// concrete P6 pipeline. The legacy P2 path can be exercised, replaced, or
// retired without reaching into UFISProcessor internals.
type UFISHandler interface {
	ShouldProcess(ctx context.Context, item WorkItem, eventTypes map[string]struct{}) (bool, error)
	ProcessClaimed(ctx context.Context, item WorkItem) error
}

var _ UFISHandler = (*UFISProcessor)(nil)

type Processor struct {
	store          LifecycleStore
	canonicalStore CanonicalEventStore
	normalizer     normalization.Normalizer
	validator      validation.Validator
	identity       identity.IdentityResolver
	router         routing.RouteSelector
	mapper         mapping.Mapper
	engine         port.EngineGateway
	workerID       string
	lease          time.Duration
	engineWait     time.Duration
	retryPolicy    reliability.RetryPolicy
	retryBudget    *reliability.RetryBudget
	circuit        *reliability.CircuitBreaker
	ufis           UFISHandler
	ufisEventTypes map[string]struct{}
}

type ProcessorOptions struct {
	WorkerID       string
	LeaseDuration  time.Duration
	EngineTimeout  time.Duration
	RetryPolicy    reliability.RetryPolicy
	RetryBudget    *reliability.RetryBudget
	CircuitBreaker *reliability.CircuitBreaker
	UFISProcessor  UFISHandler
	UFISEventTypes []string
}

type ReliabilitySnapshot struct {
	CircuitBreakerState string
	RetryBudgetUsed     int
	RetryBudgetLimit    int
}

func NewProcessor(store LifecycleStore, normalizer normalization.Normalizer, validator validation.Validator,
	identityResolver identity.IdentityResolver, selector routing.RouteSelector, mapper mapping.Mapper,
	engine port.EngineGateway, options ProcessorOptions) (*Processor, error) {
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
	var canonicalStore CanonicalEventStore
	if store, ok := store.(CanonicalEventStore); ok {
		canonicalStore = store
	}
	return &Processor{
		store: store, normalizer: normalizer, validator: validator,
		canonicalStore: canonicalStore,
		identity:       identityResolver, router: selector, mapper: mapper,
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
	// Phase 3 ARCH-002: orchestration decides UFIS resume claim policy; persistence executes the query.
	policy := ClaimPolicy{AllowUFISResumeWhenPostedSetExists: true}
	item, ok, err := p.store.ClaimNext(ctx, p.workerID, p.lease, policy)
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

	canonical, tenant, route, handled, err := prepareClaimed(ctx, item, p.normalizer, p.validator, p.canonicalStore,
		p.identity, p.router, func(failCtx context.Context, failItem WorkItem, code, class, message string) error {
			return p.fail(failCtx, failItem, contracts.StatusTerminalFailed, code, class, message)
		})
	if handled {
		return true, err
	}
	if err != nil {
		return true, err
	}
	mapped, err := p.mapper.Map(ctx, tenant, canonical, route)
	if err != nil {
		return true, p.fail(ctx, item, contracts.StatusTerminalFailed, "MAPPING_FAILED", "mapping", err.Error())
	}
	if !p.circuit.Allow() {
		return true, p.scheduleRetry(ctx, item, contracts.StatusProcessing, item.Version, mapped, "CIRCUIT_BREAKER_OPEN", "retryable", "engine circuit breaker is open", nil)
	}

	submittedVersion, err := p.store.Transition(ctx, EventTransition{
		EventID: item.Envelope.EventID, From: contracts.StatusProcessing,
		To: contracts.StatusSubmitted, ExpectedVersion: item.Version,
		FencingToken: item.FencingToken, AttemptCount: item.AttemptCount,
		MappingID: mapped.MappingID, MappingVersion: mapped.MappingVersion,
		RecordAttempt:    true,
		RecordSubmission: true,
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
