package orchestration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
	"github.com/osmai4603-collab/accountant_integration/internal/identity"
	"github.com/osmai4603-collab/accountant_integration/internal/mapping"
	"github.com/osmai4603-collab/accountant_integration/internal/routing"
	"github.com/osmai4603-collab/accountant_integration/internal/validation"
)

type fakeLifecycleStore struct {
	item            WorkItem
	available       bool
	transitions     []EventTransition
	canonicalEvent  *contracts.EconomicEvent
	canonicalOK     bool
	canonicalErrors []byte
}

func (s *fakeLifecycleStore) ClaimNext(context.Context, string, time.Duration, ClaimPolicy) (WorkItem, bool, error) {
	if !s.available {
		return WorkItem{}, false, nil
	}
	s.available = false
	return s.item, true, nil
}

func (s *fakeLifecycleStore) Transition(_ context.Context, transition EventTransition) (int64, error) {
	if transition.From != s.item.Status || transition.ExpectedVersion != s.item.Version || transition.FencingToken != s.item.FencingToken {
		return 0, ErrStaleLease
	}
	if err := contracts.ValidateTransition(transition.From, transition.To); err != nil {
		return 0, err
	}
	s.transitions = append(s.transitions, transition)
	s.item.Status = transition.To
	s.item.Version++
	return s.item.Version, nil
}

func (s *fakeLifecycleStore) SaveCanonicalEvent(_ context.Context, event contracts.EconomicEvent, validationOK bool, validationErrors []byte) error {
	s.canonicalEvent = &event
	s.canonicalOK = validationOK
	s.canonicalErrors = append([]byte(nil), validationErrors...)
	return nil
}

type fakeNormalizer struct{ event contracts.EconomicEvent }

func (n fakeNormalizer) Normalize(context.Context, contracts.EventEnvelope) (contracts.EconomicEvent, error) {
	return n.event, nil
}

type fakeValidator struct{ report validation.ValidationReport }

func (v fakeValidator) Validate(context.Context, contracts.EconomicEvent) validation.ValidationReport {
	return v.report
}

type fakeIdentityResolver struct {
	tenant identity.TenantContext
	err    error
}

func (r fakeIdentityResolver) Resolve(context.Context, string, string, uuid.UUID, string) (identity.TenantContext, error) {
	return r.tenant, r.err
}

type fakeMapper struct {
	result mapping.MappingResult
	err    error
}

func (m fakeMapper) Map(context.Context, identity.TenantContext, contracts.EconomicEvent, routing.ProcessingRoute) (mapping.MappingResult, error) {
	return m.result, m.err
}

type fakeEngine struct {
	submitResult port.EngineResult
	submitErr    error
	statusResult port.EngineResult
	statusErr    error
	submits      int
	lookups      int
}

func (e *fakeEngine) Submit(context.Context, port.EngineCommand) (port.EngineResult, error) {
	e.submits++
	return e.submitResult, e.submitErr
}
func (e *fakeEngine) GetStatus(context.Context, uuid.UUID, string, string) (port.EngineResult, error) {
	e.lookups++
	return e.statusResult, e.statusErr
}
func (e *fakeEngine) HealthCheck(context.Context) error { return nil }

func processorFixture(t *testing.T, itemStatus contracts.EventStatus, report validation.ValidationReport, engine *fakeEngine, resolverErr error) (*Processor, *fakeLifecycleStore) {
	t.Helper()
	company := uuid.New()
	envelope := contracts.EventEnvelope{
		EventID: "event-1", EventType: "commerce.sale.completed", SchemaVersion: "1.0",
		TenantID: "tenant-a", CompanyID: company.String(), LedgerID: "ledger-a",
		SourceSystem: "pos", SourceEventID: "sale-1", CorrelationID: "corr-1",
		IdempotencyKey: "idem-1", EffectiveAt: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC),
	}
	store := &fakeLifecycleStore{available: true, item: WorkItem{Envelope: envelope, Status: itemStatus, Version: 4, FencingToken: 2, AttemptCount: 1}}
	canonical := contracts.EconomicEvent{Envelope: envelope}
	normalizer := fakeNormalizer{event: canonical}
	validator := fakeValidator{report: report}
	resolver := fakeIdentityResolver{tenant: identity.TenantContext{TenantID: "tenant-a", CompanyID: company, LedgerID: "ledger-a", SourceSystem: "pos"}, err: resolverErr}
	selector := routing.NewSelector()
	mapper := fakeMapper{result: mapping.MappingResult{MappingID: uuid.New(), MappingVersion: 7}}
	processor, err := NewProcessor(store, normalizer, validator, resolver, selector, mapper, engine, ProcessorOptions{WorkerID: "worker-1", LeaseDuration: time.Minute, EngineTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return processor, store
}

func TestPrepareClaimedAcceptsExplicitNilCanonicalStore(t *testing.T) {
	company := uuid.New()
	envelope := contracts.EventEnvelope{
		EventID: "event-nil-store", EventType: "commerce.sale.completed", SchemaVersion: "1.0",
		TenantID: "tenant-a", CompanyID: company.String(), LedgerID: "ledger-a",
		SourceSystem: "pos", SourceEventID: "sale-nil", CorrelationID: "corr-nil",
		IdempotencyKey: "idem-nil",
	}
	item := WorkItem{Envelope: envelope, Status: contracts.StatusProcessing, Version: 1}
	canonical := contracts.EconomicEvent{Envelope: envelope}

	got, _, _, handled, err := prepareClaimed(
		context.Background(),
		item,
		fakeNormalizer{event: canonical},
		fakeValidator{report: validation.ValidationReport{}},
		nil,
		fakeIdentityResolver{tenant: identity.TenantContext{TenantID: "tenant-a", CompanyID: company, LedgerID: "ledger-a", SourceSystem: "pos"}},
		routing.NewSelector(),
		func(context.Context, WorkItem, string, string, string) error { return nil },
	)
	if err != nil || handled {
		t.Fatalf("prepareClaimed() with nil canonical store = handled %v, err %v", handled, err)
	}
	if got.Envelope.EventID != envelope.EventID {
		t.Fatalf("prepareClaimed() canonical event = %#v", got)
	}
}

func TestProcessOnePersistsCanonicalEvent(t *testing.T) {
	engine := &fakeEngine{submitResult: port.EngineResult{Status: port.StatusPosted, EntryID: uuid.NewString()}}
	processor, store := processorFixture(t, contracts.StatusProcessing, validation.ValidationReport{}, engine, nil)
	worked, err := processor.ProcessOne(context.Background())
	if err != nil || !worked {
		t.Fatalf("ProcessOne() = %v, %v", worked, err)
	}
	if store.canonicalEvent == nil || store.canonicalEvent.Envelope.EventID != store.item.Envelope.EventID {
		t.Fatalf("canonical event was not persisted: %#v", store.canonicalEvent)
	}
	if !store.canonicalOK || string(store.canonicalErrors) != "[]" {
		t.Fatalf("valid canonical event provenance = valid:%v errors:%s", store.canonicalOK, store.canonicalErrors)
	}
}

func TestProcessOneMarksPostedOnlyAfterConfirmedEngineResult(t *testing.T) {
	engine := &fakeEngine{submitResult: port.EngineResult{Status: port.StatusPosted, EntryID: uuid.NewString(), EntryNumber: "J-1"}}
	processor, store := processorFixture(t, contracts.StatusProcessing, validation.ValidationReport{}, engine, nil)
	worked, err := processor.ProcessOne(context.Background())
	if err != nil || !worked {
		t.Fatalf("ProcessOne() = %v, %v", worked, err)
	}
	if len(store.transitions) != 2 || store.transitions[0].To != contracts.StatusSubmitted || store.transitions[1].To != contracts.StatusPosted || store.item.Status != contracts.StatusPosted {
		t.Fatalf("unexpected lifecycle transitions: %#v", store.transitions)
	}
	if store.transitions[1].From != contracts.StatusSubmitted || store.transitions[1].MappingVersion != 7 {
		t.Fatalf("posted transition lost submission or mapping provenance: %#v", store.transitions[1])
	}
}

func TestProcessOneTerminatesValidationFailureWithoutSubmitting(t *testing.T) {
	engine := &fakeEngine{}
	processor, store := processorFixture(t, contracts.StatusProcessing, validation.ValidationReport{
		Issues: []validation.ValidationIssue{{Code: "TOTAL_MISMATCH"}},
		Detail: "sale totals do not balance",
	}, engine, nil)
	worked, err := processor.ProcessOne(context.Background())
	if err != nil || !worked {
		t.Fatalf("ProcessOne() = %v, %v", worked, err)
	}
	if engine.submits != 0 || len(store.transitions) != 1 || store.item.Status != contracts.StatusTerminalFailed {
		t.Fatalf("validation failure reached engine or wrong status: submits=%d transitions=%#v", engine.submits, store.transitions)
	}
}

func TestProcessOneReconcilesAmbiguousSubmission(t *testing.T) {
	engine := &fakeEngine{submitResult: port.EngineResult{Status: port.StatusInProgress}, submitErr: errors.New("submission still in progress")}
	processor, store := processorFixture(t, contracts.StatusProcessing, validation.ValidationReport{}, engine, nil)
	if _, err := processor.ProcessOne(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(store.transitions) != 3 || engine.lookups != 1 || store.item.Status != contracts.StatusReconciliationRequired ||
		store.transitions[1].To != contracts.StatusReconciliationRequired || store.transitions[2].To != contracts.StatusReconciliationRequired {
		t.Fatalf("ambiguous result was not held for reconciliation: %#v", store.transitions)
	}
}

func TestTimedOutSubmissionPersistsReconciliationBeforeGetStatus(t *testing.T) {
	engine := &fakeEngine{
		submitErr:    context.DeadlineExceeded,
		statusResult: port.EngineResult{Status: port.StatusPosted, EntryID: uuid.NewString()},
	}
	processor, store := processorFixture(t, contracts.StatusProcessing, validation.ValidationReport{}, engine, nil)
	worked, err := processor.ProcessOne(context.Background())
	if err != nil || !worked {
		t.Fatalf("ProcessOne() = %v, %v", worked, err)
	}
	if engine.submits != 1 || engine.lookups != 1 || store.item.Status != contracts.StatusPosted {
		t.Fatalf("ambiguous submit was not resolved by one status lookup: submits=%d lookups=%d status=%s", engine.submits, engine.lookups, store.item.Status)
	}
	if len(store.transitions) != 3 || store.transitions[0].To != contracts.StatusSubmitted ||
		store.transitions[1].To != contracts.StatusReconciliationRequired ||
		store.transitions[2].From != contracts.StatusReconciliationRequired || store.transitions[2].To != contracts.StatusPosted {
		t.Fatalf("expected SUBMITTED -> RECONCILIATION_REQUIRED -> POSTED, got %#v", store.transitions)
	}
	if store.transitions[2].MappingVersion != 7 {
		t.Fatalf("status resolution lost mapping provenance: %#v", store.transitions[2])
	}
}

func TestSubmittedRecoveryUsesGetStatusWithoutBlindResubmit(t *testing.T) {
	engine := &fakeEngine{statusResult: port.EngineResult{Status: port.StatusPosted, EntryID: uuid.NewString()}}
	processor, store := processorFixture(t, contracts.StatusSubmitted, validation.ValidationReport{}, engine, nil)
	if _, err := processor.ProcessOne(context.Background()); err != nil {
		t.Fatal(err)
	}
	if engine.submits != 0 || engine.lookups != 1 || store.item.Status != contracts.StatusPosted {
		t.Fatalf("submitted recovery should resolve status, got submits=%d lookups=%d status=%s", engine.submits, engine.lookups, store.item.Status)
	}
}

func TestIdentityMismatchIsTerminal(t *testing.T) {
	engine := &fakeEngine{}
	processor, store := processorFixture(t, contracts.StatusProcessing, validation.ValidationReport{}, engine, identity.ErrUnauthorizedSourceBinding)
	if _, err := processor.ProcessOne(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(store.transitions) != 1 || store.transitions[0].FailureCode != "UNAUTHORIZED_SOURCE_BINDING" || store.item.Status != contracts.StatusTerminalFailed {
		t.Fatalf("unexpected identity failure transition: %#v", store.transitions)
	}
}
