package orchestration

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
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
	"github.com/shopspring/decimal"
)

var errUFISFakePostingConflict = errors.New("fake UFIS posting conflict")

type staticPlanSource struct{ input derivation.DerivationInput }

func (s staticPlanSource) EffectivePlan(context.Context, contracts.EconomicEvent) (derivation.DerivationInput, error) {
	return s.input, nil
}

type failedPlanSource struct{}

func (failedPlanSource) EffectivePlan(context.Context, contracts.EconomicEvent) (derivation.DerivationInput, error) {
	return derivation.DerivationInput{}, errors.New("plan source unavailable after first attempt")
}

type failedPlanner struct{}

func (failedPlanner) Plan(ctx context.Context, _ contracts.EconomicEvent) (derivation.DerivationInput, error) {
	return derivation.DerivationInput{}, errors.New("plan source unavailable after first attempt")
}

type fakeUFISDerivationStore struct {
	result derivation.DerivationResult
	has    bool
}

func (s *fakeUFISDerivationStore) Save(_ context.Context, result derivation.DerivationResult) error {
	if s.has && len(s.result.Events) != len(result.Events) {
		return errors.New("derivation replay conflict")
	}
	s.result, s.has = result, true
	return nil
}
func (s *fakeUFISDerivationStore) HasParent(context.Context, string) (bool, error) { return s.has, nil }
func (s *fakeUFISDerivationStore) Load(context.Context, string) (derivation.DerivationResult, bool, error) {
	return s.result, s.has, nil
}

type fakeUFISRuleStore struct {
	evaluations map[string]contracts.RuleEvaluation
	saves       int
}

func (s *fakeUFISRuleStore) LoadEvaluations(context.Context, string) (map[string]contracts.RuleEvaluation, error) {
	copy := make(map[string]contracts.RuleEvaluation, len(s.evaluations))
	for id, evaluation := range s.evaluations {
		copy[id] = evaluation
	}
	return copy, nil
}
func (s *fakeUFISRuleStore) SaveEvaluationAndStatus(_ context.Context, evaluation contracts.RuleEvaluation) error {
	if old, ok := s.evaluations[evaluation.DerivedEventID]; ok && old.ID != evaluation.ID {
		return errors.New("rule evaluation replay conflict")
	}
	s.evaluations[evaluation.DerivedEventID] = evaluation
	s.saves++
	return nil
}

type fakeUFISEvaluator struct {
	outcomes map[string]rules.Outcome
	calls    int
}

func (e *fakeUFISEvaluator) Evaluate(_ context.Context, event contracts.DerivedFinancialEvent) (rules.Evaluation, error) {
	e.calls++
	outcome := e.outcomes[event.SourceLineKey]
	if !outcome.Valid() {
		outcome = rules.OutcomeEligible
	}
	return rules.Evaluation{Outcome: outcome, ReasonCode: "TEST_RULE", RuleID: "plan-rule", RuleVersion: "1",
		KnowledgeReleaseID: event.KnowledgeReleaseID, EventDictionaryVersion: event.EventDictionaryVersion,
		DataDictionaryVersion: event.DataDictionaryVersion, FinancialRulesVersion: "fr-1",
		AccountingMappingVersion: "am-1", ContractSchemaVersion: event.ContractSchemaVersion,
		MeasuredAmount: event.Amount}, nil
}

type fakeUFISMapper struct{ drafts int }

func (m fakeUFISMapper) MapDerivedMany(_ context.Context, tenant identity.TenantContext, event contracts.DerivedFinancialEvent,
	decision rules.Evaluation, _ routing.ProcessingRoute) ([]mapping.DerivedMappingResult, error) {
	if decision.Outcome != rules.OutcomeEligible {
		return nil, nil
	}
	results := make([]mapping.DerivedMappingResult, 0, m.drafts)
	for i := 0; i < m.drafts; i++ {
		key := fmt.Sprintf("%s-draft-%d", event.SubIdempotencyKey, i+1)
		results = append(results, mapping.DerivedMappingResult{CommandKey: key, MappingID: "mapping-v1",
			MappingVersion: "1", RuleID: decision.RuleID, RuleVersion: decision.RuleVersion,
			KnowledgeReleaseID: decision.KnowledgeReleaseID,
			Command: port.EngineCommand{EventID: event.ParentEventID, EventType: event.FinancialEventCode,
				CompanyID: tenant.CompanyID, TenantID: tenant.TenantID, LedgerID: tenant.LedgerID,
				SourceSystem: tenant.SourceSystem, IdempotencyKey: key, EffectiveAt: event.EffectiveAt}})
	}
	return results, nil
}

type fakeUFISEngine struct {
	mu              sync.Mutex
	submitResults   map[string][]port.EngineResult
	statusResults   map[string]port.EngineResult
	afterInProgress map[string]port.EngineResult
	submitCount     map[string]int
	lookupCount     map[string]int
}

func newFakeUFISEngine() *fakeUFISEngine {
	return &fakeUFISEngine{submitResults: map[string][]port.EngineResult{}, statusResults: map[string]port.EngineResult{},
		afterInProgress: map[string]port.EngineResult{}, submitCount: map[string]int{}, lookupCount: map[string]int{}}
}
func (e *fakeUFISEngine) Submit(_ context.Context, command port.EngineCommand) (port.EngineResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	key := command.IdempotencyKey
	e.submitCount[key]++
	results := e.submitResults[key]
	if len(results) == 0 {
		result := port.EngineResult{Status: port.StatusPosted, EntryID: uuid.NewString()}
		e.statusResults[key] = result
		return result, nil
	}
	result := results[0]
	e.submitResults[key] = results[1:]
	if result.Status == port.StatusPosted {
		e.statusResults[key] = result
	}
	if result.Status == port.StatusInProgress {
		if after, ok := e.afterInProgress[key]; ok {
			e.statusResults[key] = after
		}
	}
	return result, nil
}
func (e *fakeUFISEngine) GetStatus(_ context.Context, _ uuid.UUID, _ string, key string) (port.EngineResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.lookupCount[key]++
	result, ok := e.statusResults[key]
	if !ok {
		return port.EngineResult{}, port.ErrStatusNotFound
	}
	return result, nil
}
func (*fakeUFISEngine) HealthCheck(context.Context) error { return nil }

type fakeUFISReversal struct {
	entries       []string
	commands      []port.ReverseCommand
	results       map[string]port.EngineResult
	errOnce       bool
	unknownErrors int
}

func (r *fakeUFISReversal) ReverseEntry(_ context.Context, cmd port.ReverseCommand) (port.EngineResult, error) {
	r.entries = append(r.entries, cmd.EntryID)
	r.commands = append(r.commands, cmd)
	if r.results == nil {
		r.results = make(map[string]port.EngineResult)
	}
	result, exists := r.results[cmd.EntryID]
	if !exists {
		result = port.EngineResult{Status: port.StatusPosted, EntryID: uuid.NewString()}
		r.results[cmd.EntryID] = result
	}
	if r.errOnce {
		r.errOnce = false
		r.unknownErrors++
		return port.EngineResult{Status: port.StatusInProgress}, errors.New("reversal outcome unknown")
	}
	return result, nil
}

type fakeUFISPostingStore struct {
	mu       sync.Mutex
	status   contracts.EventStatus
	version  int64
	fence    int64
	sets     map[uuid.UUID]UFISPostingSet
	attempts map[string]UFISPostingAttempt
}

func newFakeUFISPostingStore(item WorkItem) *fakeUFISPostingStore {
	return &fakeUFISPostingStore{status: item.Status, version: item.Version, fence: item.FencingToken,
		sets: map[uuid.UUID]UFISPostingSet{}, attempts: map[string]UFISPostingAttempt{}}
}
func (s *fakeUFISPostingStore) HasParent(context.Context, string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sets) > 0, nil
}
func (s *fakeUFISPostingStore) Ensure(_ context.Context, item WorkItem, requested UFISPostingSet) (UFISPostingSet, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.status != item.Status || s.version != item.Version || s.fence != item.FencingToken {
		return UFISPostingSet{}, 0, ErrStaleLease
	}
	s.version++
	set, exists := s.sets[requested.ID]
	if !exists {
		set = requested
		set.Version = 1
		set.FencingToken = item.FencingToken
		set.Members = append([]UFISPostingMember(nil), requested.Members...)
	} else {
		if set.ParentEventID != requested.ParentEventID || set.Policy != requested.Policy || len(set.Members) != len(requested.Members) {
			return UFISPostingSet{}, 0, errors.New("posting replay conflict")
		}
		for _, expected := range requested.Members {
			found := false
			for _, current := range set.Members {
				if current.CommandKey == expected.CommandKey && current.DerivedEventID == expected.DerivedEventID {
					found = true
					break
				}
			}
			if !found {
				return UFISPostingSet{}, 0, errors.New("posting member replay conflict")
			}
		}
		set.Version++
		set.FencingToken = item.FencingToken
	}
	s.sets[requested.ID] = set
	return cloneUFISSet(set), s.version, nil
}
func (s *fakeUFISPostingStore) GetByParent(_ context.Context, parent string) ([]UFISPostingSet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var sets []UFISPostingSet
	for _, set := range s.sets {
		if set.ParentEventID == parent {
			sets = append(sets, cloneUFISSet(set))
		}
	}
	return sets, nil
}
func (s *fakeUFISPostingStore) Apply(_ context.Context, item WorkItem, mutation UFISPostingMutation) (UFISPostingCommit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.status != item.Status || s.version != item.Version || s.fence != item.FencingToken {
		return UFISPostingCommit{}, ErrStaleLease
	}
	set, ok := s.sets[mutation.SetID]
	if !ok || set.Version != mutation.ExpectedSetVersion || set.FencingToken != item.FencingToken {
		return UFISPostingCommit{}, errUFISFakePostingConflict
	}
	if mutation.CommandKey != "" {
		found := false
		for i := range set.Members {
			if set.Members[i].CommandKey != mutation.CommandKey {
				continue
			}
			if set.Members[i].Status != mutation.MemberFrom {
				return UFISPostingCommit{}, errUFISFakePostingConflict
			}
			set.Members[i].Status = mutation.MemberTo
			if mutation.EngineEntryID != "" {
				set.Members[i].EngineEntryID = mutation.EngineEntryID
			}
			found = true
			break
		}
		if !found {
			return UFISPostingCommit{}, errUFISFakePostingConflict
		}
	}
	if mutation.Attempt != nil {
		key := mutation.SetID.String() + ":" + mutation.Attempt.IdempotencyKey
		if old, ok := s.attempts[key]; ok && (old.ResultStatus != mutation.Attempt.ResultStatus || old.Operation != mutation.Attempt.Operation) {
			return UFISPostingCommit{}, errUFISFakePostingConflict
		}
		s.attempts[key] = *mutation.Attempt
	}
	if mutation.SetTo != "" {
		set.Status = mutation.SetTo
	}
	set.Version++
	s.sets[set.ID] = set
	parentStatus := s.status
	if mutation.ParentTo != "" {
		parentStatus = mutation.ParentTo
	}
	if mutation.ReconcileParent {
		parentStatus = s.aggregateLocked(s.status)
	}
	if parentStatus != s.status {
		if err := contracts.ValidateTransition(s.status, parentStatus); err != nil {
			return UFISPostingCommit{}, err
		}
	}
	s.status = parentStatus
	s.version++
	return UFISPostingCommit{ParentVersion: s.version, ParentStatus: s.status, SetVersion: set.Version}, nil
}
func (s *fakeUFISPostingStore) aggregateLocked(current contracts.EventStatus) contracts.EventStatus {
	var recon, partial, open, posted, failed bool
	for _, set := range s.sets {
		switch set.Status {
		case "RECONCILIATION_REQUIRED", "COMPENSATING":
			recon = true
		case "PARTIALLY_POSTED":
			partial = true
		case "PENDING", "SUBMITTING":
			open = true
		case "POSTED":
			posted = true
		case "FAILED":
			failed = true
		}
	}
	switch {
	case recon:
		return contracts.StatusReconciliationRequired
	case partial || posted && open:
		return contracts.StatusPartiallyPosted
	case open:
		return current
	case posted && !failed:
		return contracts.StatusPosted
	case posted:
		return contracts.StatusPartiallyPosted
	case failed:
		return contracts.StatusTerminalFailed
	default:
		return current
	}
}
func (s *fakeUFISPostingStore) reclaim(item WorkItem, targetStatus contracts.EventStatus) WorkItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = targetStatus
	s.version++
	s.fence++
	item.Status, item.Version, item.FencingToken = s.status, s.version, s.fence
	item.AttemptCount++
	if targetStatus == contracts.StatusProcessing {
		item.RetryAttempt++
	}
	return item
}
func cloneUFISSet(set UFISPostingSet) UFISPostingSet {
	set.Members = append([]UFISPostingMember(nil), set.Members...)
	return set
}

type ufisFixture struct {
	processor  *UFISProcessor
	item       WorkItem
	posting    *fakeUFISPostingStore
	derivation *fakeUFISDerivationStore
	rules      *fakeUFISRuleStore
	evaluator  *fakeUFISEvaluator
	engine     *fakeUFISEngine
	reversal   *fakeUFISReversal
	lifecycle  *fakeLifecycleStore
}

func newUFISFixture(t *testing.T, policies []contracts.PostingPolicy, outcomes []rules.Outcome, drafts int, saved bool) *ufisFixture {
	t.Helper()
	company := uuid.New()
	release := uuid.New()
	at := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	envelope := contracts.EventEnvelope{EventID: "ufis-event-1", EventType: "commerce.sale.completed", SchemaVersion: "1.0",
		TenantID: "tenant-a", CompanyID: company.String(), LedgerID: "ledger-a", SourceSystem: "pos", SourceEventID: "sale-1",
		CorrelationID: "corr-1", IdempotencyKey: "idem-ufis-1", OccurredAt: at, EffectiveAt: at, ReceivedAt: at}
	canonical := contracts.EconomicEvent{Envelope: envelope}
	money, err := contracts.NewMoney(decimal.NewFromInt(100), "SAR")
	if err != nil {
		t.Fatal(err)
	}
	specs := make([]derivation.DerivativeSpec, len(policies))
	for i, policy := range policies {
		specs[i] = derivation.DerivativeSpec{FinancialEventCode: fmt.Sprintf("SALE_%d", i+1), SourceLineKey: fmt.Sprintf("line-%d", i+1),
			SemanticTargetKey: fmt.Sprintf("target-%d", i+1), Amount: money, PostingPolicy: policy}
	}
	input := derivation.DerivationInput{Rule: derivation.RuleRef{ID: "plan-rule", Version: "1", ReasonCode: "TEST_PLAN"},
		KnowledgeRelease: derivation.KnowledgeRelease{ID: release.String(), EventDictionaryVersion: "ed-1", DataDictionaryVersion: "dd-1",
			FinancialRulesVersion: "fr-1", AccountingMappingVersion: "am-1", ContractSchemaVersion: "cs-1"}, DecidedAt: at, Derivatives: specs}
	planner, err := derivation.NewPlanner(staticPlanSource{input: input})
	if err != nil {
		t.Fatal(err)
	}
	planned, err := planner.Plan(context.Background(), canonical)
	if err != nil {
		t.Fatal(err)
	}
	derived, err := derivation.NewService().Derive(context.Background(), canonical, planned)
	if err != nil {
		t.Fatal(err)
	}
	initialStatus := contracts.StatusProcessing
	item := WorkItem{Envelope: envelope, Status: initialStatus, Version: 4, FencingToken: 2, AttemptCount: 1}
	lifecycle := &fakeLifecycleStore{available: true, item: item}
	posting := newFakeUFISPostingStore(item)
	derivationStore := &fakeUFISDerivationStore{}
	ruleStore := &fakeUFISRuleStore{evaluations: map[string]contracts.RuleEvaluation{}}
	evaluator := &fakeUFISEvaluator{outcomes: map[string]rules.Outcome{}}
	for i, event := range derived.Events {
		outcome := rules.OutcomeEligible
		if i < len(outcomes) && outcomes[i].Valid() {
			outcome = outcomes[i]
		}
		evaluator.outcomes[event.SourceLineKey] = outcome
		if saved {
			evaluation := contracts.RuleEvaluation{ID: uuid.NewString(), DerivedEventID: event.DerivedEventID, Outcome: string(outcome),
				ReasonCode: "SAVED_RULE", RuleID: "plan-rule", RuleVersion: "1", KnowledgeReleaseID: release.String(),
				EventDictionaryVersion: "ed-1", DataDictionaryVersion: "dd-1", FinancialRulesVersion: "fr-1",
				AccountingMappingVersion: "am-1", ContractSchemaVersion: "cs-1", EvaluatedAt: event.EffectiveAt}
			if outcome == rules.OutcomeEligible {
				evaluation.MeasuredAmount = event.Amount
			}
			ruleStore.evaluations[event.DerivedEventID] = evaluation
		}
	}
	engine := newFakeUFISEngine()
	reversal := &fakeUFISReversal{}
	companyID := company
	resolver := fakeIdentityResolver{tenant: identity.TenantContext{TenantID: "tenant-a", CompanyID: companyID, LedgerID: "ledger-a", SourceSystem: "pos"}}
	processor, err := NewUFISProcessor(lifecycle, fakeNormalizer{event: canonical}, fakeValidator{report: validation.ValidationReport{}}, resolver,
		routing.NewSelector(), planner, derivation.NewService(), derivationStore, evaluator, ruleStore, fakeUFISMapper{drafts: drafts}, posting, engine, reversal,
		UFISProcessorOptions{EngineTimeout: time.Second, RetryPolicy: reliability.RetryPolicy{BaseDelay: time.Millisecond, MaxDelay: time.Second, MaxAttempts: 5, RandomInt63n: func(int64) int64 { return 0 }}})
	if err != nil {
		t.Fatal(err)
	}
	return &ufisFixture{processor: processor, item: item, posting: posting, derivation: derivationStore, rules: ruleStore, evaluator: evaluator, engine: engine, reversal: reversal, lifecycle: lifecycle}
}

func TestUFISProcessorReusesSavedRuleDecisionAndSupportsOneToManyMapping(t *testing.T) {
	fixture := newUFISFixture(t, []contracts.PostingPolicy{contracts.PostingPolicyIndependent}, nil, 2, true)
	legacyEngine := &fakeEngine{}
	legacyMapper := fakeMapper{result: mapping.MappingResult{MappingID: uuid.New(), MappingVersion: 1}}
	processor, err := NewProcessor(fixture.lifecycle, fakeNormalizer{event: contracts.EconomicEvent{Envelope: fixture.item.Envelope}}, fakeValidator{report: validation.ValidationReport{}},
		fakeIdentityResolver{}, routing.NewSelector(), legacyMapper, legacyEngine, ProcessorOptions{UFISProcessor: fixture.processor, UFISEventTypes: []string{"commerce.sale.completed"}})
	if err != nil {
		t.Fatal(err)
	}

	worked, err := processor.ProcessOne(context.Background())
	if err != nil || !worked {
		t.Fatalf("ProcessOne() = %v, %v", worked, err)
	}
	if fixture.evaluator.calls != 0 {
		t.Fatalf("replay reevaluated saved rule evidence %d times", fixture.evaluator.calls)
	}
	sets, err := fixture.posting.GetByParent(context.Background(), fixture.item.Envelope.EventID)
	if err != nil || len(sets) != 1 || len(sets[0].Members) != 2 {
		t.Fatalf("1-to-N posting group = %#v, %v", sets, err)
	}
	if sets[0].Members[0].DerivedEventID != sets[0].Members[1].DerivedEventID {
		t.Fatal("mapping drafts were not attached to the same derived event")
	}
	if fixture.engine.submitCount[sets[0].Members[0].CommandKey] != 1 || fixture.engine.submitCount[sets[0].Members[1].CommandKey] != 1 {
		t.Fatalf("expected both mapped drafts submitted once: %#v", fixture.engine.submitCount)
	}
	if fixture.posting.status != contracts.StatusPosted {
		t.Fatalf("parent status = %s, want POSTED", fixture.posting.status)
	}
}

func TestUFISProcessorRunsReturnThroughNormalizationValidationRoutingAndUFIS(t *testing.T) {
	fixture := newUFISFixture(t, []contracts.PostingPolicy{contracts.PostingPolicyIndependent}, nil, 1, false)
	fixture.item.Envelope.EventType = "commerce.return.completed"
	fixture.item.Envelope.SchemaVersion = "1.0"
	fixture.item.Envelope.Payload = []byte(`{"document_id":"return-1","currency":"SAR","customer_ref":"customer-1","lines":[{"line_id":"line-1","item_ref":"sku-1","quantity":1,"unit_price":100,"net_amount":100}],"taxes":[],"discounts":[],"totals":{"subtotal":100,"discount":0,"tax":0,"total":100}}`)
	fixture.processor.normalizer = normalization.NewDefaultRegistry()
	fixture.processor.validator = validation.NewValidator()
	fixture.processor.router = routing.NewSelector()

	if err := fixture.processor.ProcessClaimed(context.Background(), fixture.item); err != nil {
		t.Fatal(err)
	}
	if !fixture.derivation.has {
		t.Fatal("return did not reach UFIS derivation")
	}
	if fixture.evaluator.calls != 1 {
		t.Fatalf("rule evaluator calls = %d, want 1", fixture.evaluator.calls)
	}
	sets, err := fixture.posting.GetByParent(context.Background(), fixture.item.Envelope.EventID)
	if err != nil || len(sets) != 1 || len(sets[0].Members) != 1 {
		t.Fatalf("return did not reach derived mapping/posting: %#v, %v", sets, err)
	}
}

func TestUFISProcessorRunsProformaToZeroImpactOutcome(t *testing.T) {
	fixture := newUFISFixture(t, nil, nil, 0, false)
	fixture.item.Envelope.EventType = "commerce.proforma.issued"
	fixture.item.Envelope.SchemaVersion = "1.0"
	fixture.item.Envelope.Payload = []byte(`{"document_id":"proforma-1","currency":"SAR","lines":[{"item_ref":"sku-1","quantity":1,"unit_price":0,"net_amount":0}],"taxes":[],"discounts":[],"totals":{"subtotal":0,"discount":0,"tax":0,"total":0}}`)
	fixture.processor.normalizer = normalization.NewDefaultRegistry()
	fixture.processor.validator = validation.NewValidator()
	fixture.processor.router = routing.NewSelector()

	if err := fixture.processor.ProcessClaimed(context.Background(), fixture.item); err != nil {
		t.Fatal(err)
	}
	if !fixture.derivation.has || fixture.lifecycle.item.Status != contracts.StatusNoFinancialImpact {
		t.Fatalf("proforma did not complete as a persisted zero-impact UFIS event: derivation=%v status=%s", fixture.derivation.has, fixture.lifecycle.item.Status)
	}
	if fixture.evaluator.calls != 0 {
		t.Fatalf("zero-impact proforma unexpectedly evaluated financial rules %d times", fixture.evaluator.calls)
	}
	sets, err := fixture.posting.GetByParent(context.Background(), fixture.item.Envelope.EventID)
	if err != nil || len(sets) != 0 {
		t.Fatalf("zero-impact proforma created posting sets: %#v, %v", sets, err)
	}
}

func TestUFISProcessorPendingMemberSubmitsWithoutStatusLookup(t *testing.T) {
	fixture := newUFISFixture(t, []contracts.PostingPolicy{contracts.PostingPolicyIndependent}, nil, 1, false)
	if err := fixture.processor.ProcessClaimed(context.Background(), fixture.item); err != nil {
		t.Fatal(err)
	}
	key := fixture.singleCommandKey(t)
	if fixture.engine.lookupCount[key] != 0 {
		t.Fatalf("PENDING member status lookups = %d, want 0", fixture.engine.lookupCount[key])
	}
	if fixture.engine.submitCount[key] != 1 {
		t.Fatalf("PENDING member submissions = %d, want 1", fixture.engine.submitCount[key])
	}
}

func TestUFISProcessorResumesUnknownEngineResultByStatusLookup(t *testing.T) {
	fixture := newUFISFixture(t, []contracts.PostingPolicy{contracts.PostingPolicyIndependent}, nil, 1, false)
	plan, _ := fixture.processor.planner.Plan(context.Background(), contracts.EconomicEvent{Envelope: fixture.item.Envelope})
	derived, _ := derivation.NewService().Derive(context.Background(), contracts.EconomicEvent{Envelope: fixture.item.Envelope}, plan)
	key := derived.Events[0].SubIdempotencyKey + "-draft-1"
	fixture.engine.submitResults[key] = []port.EngineResult{{Status: port.StatusInProgress}}
	fixture.engine.afterInProgress[key] = port.EngineResult{Status: port.StatusPosted, EntryID: uuid.NewString()}
	if err := fixture.processor.ProcessClaimed(context.Background(), fixture.item); err != nil {
		t.Fatal(err)
	}
	if fixture.posting.status != contracts.StatusReconciliationRequired {
		t.Fatalf("unknown result parent status = %s", fixture.posting.status)
	}
	fixture.processor.planner = failedPlanner{}
	next := fixture.posting.reclaim(fixture.item, contracts.StatusReconciliationRequired)
	if err := fixture.processor.ProcessClaimed(context.Background(), next); err != nil {
		t.Fatal(err)
	}
	if fixture.engine.submitCount[key] != 1 || fixture.engine.lookupCount[key] != 1 {
		t.Fatalf("resume resubmitted unknown command: submit=%d lookup=%d", fixture.engine.submitCount[key], fixture.engine.lookupCount[key])
	}
	if fixture.evaluator.calls != 1 {
		t.Fatalf("resume reevaluated a saved rule decision; calls=%d", fixture.evaluator.calls)
	}
	if fixture.posting.status != contracts.StatusPosted {
		t.Fatalf("confirmed replay parent status = %s", fixture.posting.status)
	}
}

func TestUFISProcessorIndependentPartialReplayDoesNotResubmitPostedMember(t *testing.T) {
	fixture := newUFISFixture(t, []contracts.PostingPolicy{contracts.PostingPolicyIndependent}, nil, 2, false)
	plan, _ := fixture.processor.planner.Plan(context.Background(), contracts.EconomicEvent{Envelope: fixture.item.Envelope})
	derived, _ := derivation.NewService().Derive(context.Background(), contracts.EconomicEvent{Envelope: fixture.item.Envelope}, plan)
	postedKey := derived.Events[0].SubIdempotencyKey + "-draft-1"
	retryKey := derived.Events[0].SubIdempotencyKey + "-draft-2"
	fixture.engine.submitResults[postedKey] = []port.EngineResult{{Status: port.StatusPosted, EntryID: uuid.NewString()}}
	fixture.engine.submitResults[retryKey] = []port.EngineResult{{Status: port.StatusRetryableFailure, FailureCode: "TEMP"}, {Status: port.StatusPosted, EntryID: uuid.NewString()}}
	if err := fixture.processor.ProcessClaimed(context.Background(), fixture.item); err != nil {
		t.Fatal(err)
	}
	if fixture.posting.status != contracts.StatusRetryWait {
		t.Fatalf("retry parent status = %s", fixture.posting.status)
	}
	next := fixture.posting.reclaim(fixture.item, contracts.StatusProcessing)
	if err := fixture.processor.ProcessClaimed(context.Background(), next); err != nil {
		t.Fatal(err)
	}
	if fixture.engine.submitCount[postedKey] != 1 || fixture.engine.submitCount[retryKey] != 2 {
		t.Fatalf("partial replay counts = %#v", fixture.engine.submitCount)
	}
	if fixture.posting.status != contracts.StatusPosted {
		t.Fatalf("completed parent status = %s", fixture.posting.status)
	}
}

func TestUFISProcessorPersistsAndResumesIndependentPartialPosting(t *testing.T) {
	fixture := newUFISFixture(t,
		[]contracts.PostingPolicy{contracts.PostingPolicyIndependent, contracts.PostingPolicyIndependent},
		[]rules.Outcome{rules.OutcomeEligible, rules.OutcomeDeferred}, 2, false)
	if err := fixture.processor.ProcessClaimed(context.Background(), fixture.item); err != nil {
		t.Fatal(err)
	}
	if fixture.posting.status != contracts.StatusPartiallyPosted {
		t.Fatalf("parent status = %s, want PARTIALLY_POSTED", fixture.posting.status)
	}
	if fixture.engineSubmitTotal() != 2 {
		t.Fatalf("eligible mapping drafts submitted %d times, want 2", fixture.engineSubmitTotal())
	}
	partial := fixture.posting.reclaim(fixture.item, contracts.StatusPartiallyPosted)
	fixture.processor.planner = failedPlanner{}
	if err := fixture.processor.ProcessClaimed(context.Background(), partial); err != nil {
		t.Fatal(err)
	}
	if fixture.posting.status != contracts.StatusPartiallyPosted || fixture.engineSubmitTotal() != 2 || fixture.evaluator.calls != 2 {
		t.Fatalf("partial replay changed result: status=%s submits=%d evaluations=%d", fixture.posting.status, fixture.engineSubmitTotal(), fixture.evaluator.calls)
	}
}

func TestUFISProcessorCompensatesPostedMembersInAtomicGroup(t *testing.T) {
	fixture := newUFISFixture(t, []contracts.PostingPolicy{contracts.PostingPolicyAtomic}, nil, 2, false)
	plan, _ := fixture.processor.planner.Plan(context.Background(), contracts.EconomicEvent{Envelope: fixture.item.Envelope})
	derived, _ := derivation.NewService().Derive(context.Background(), contracts.EconomicEvent{Envelope: fixture.item.Envelope}, plan)
	first := derived.Events[0].SubIdempotencyKey + "-draft-1"
	second := derived.Events[0].SubIdempotencyKey + "-draft-2"
	entryID := uuid.NewString()
	fixture.engine.submitResults[first] = []port.EngineResult{{Status: port.StatusPosted, EntryID: entryID}}
	fixture.engine.submitResults[second] = []port.EngineResult{{Status: port.StatusEngineRejected, FailureCode: "INVALID_ACCOUNT"}}
	if err := fixture.processor.ProcessClaimed(context.Background(), fixture.item); err != nil {
		t.Fatal(err)
	}
	if len(fixture.reversal.entries) != 1 || fixture.reversal.entries[0] != entryID {
		t.Fatalf("compensated entries = %#v", fixture.reversal.entries)
	}
	if len(fixture.reversal.commands) != 1 {
		t.Fatalf("compensation commands = %#v", fixture.reversal.commands)
	}
	cmd := fixture.reversal.commands[0]
	if cmd.TenantID != "tenant-a" || cmd.ActorID != "accountant-integration-worker" ||
		cmd.CompanyID.String() != fixture.item.Envelope.CompanyID {
		t.Fatalf("compensation identity = %+v", cmd)
	}
	if fixture.posting.status != contracts.StatusTerminalFailed {
		t.Fatalf("atomic parent status = %s", fixture.posting.status)
	}
	sets, _ := fixture.posting.GetByParent(context.Background(), fixture.item.Envelope.EventID)
	if len(sets) != 1 || sets[0].Status != "FAILED" {
		t.Fatalf("atomic group did not persist failed state: %#v", sets)
	}
}

func TestUFISProcessorResumesUnknownCompensationIdempotently(t *testing.T) {
	fixture := newUFISFixture(t, []contracts.PostingPolicy{contracts.PostingPolicyAtomic}, nil, 2, false)
	plan, _ := fixture.processor.planner.Plan(context.Background(), contracts.EconomicEvent{Envelope: fixture.item.Envelope})
	derived, _ := derivation.NewService().Derive(context.Background(), contracts.EconomicEvent{Envelope: fixture.item.Envelope}, plan)
	first := derived.Events[0].SubIdempotencyKey + "-draft-1"
	second := derived.Events[0].SubIdempotencyKey + "-draft-2"
	entryID := uuid.NewString()
	fixture.engine.submitResults[first] = []port.EngineResult{{Status: port.StatusPosted, EntryID: entryID}}
	fixture.engine.submitResults[second] = []port.EngineResult{{Status: port.StatusEngineRejected, FailureCode: "INVALID_ACCOUNT"}}
	fixture.reversal.errOnce = true
	if err := fixture.processor.ProcessClaimed(context.Background(), fixture.item); err != nil {
		t.Fatal(err)
	}
	if fixture.posting.status != contracts.StatusReconciliationRequired || fixture.reversal.unknownErrors != 1 {
		t.Fatalf("unknown compensation state = %s, reversal errors=%d", fixture.posting.status, fixture.reversal.unknownErrors)
	}
	next := fixture.posting.reclaim(fixture.item, contracts.StatusReconciliationRequired)
	fixture.processor.planner = failedPlanner{}
	if err := fixture.processor.ProcessClaimed(context.Background(), next); err != nil {
		t.Fatal(err)
	}
	if fixture.posting.status != contracts.StatusTerminalFailed {
		t.Fatalf("compensated parent state = %s, want terminal failure", fixture.posting.status)
	}
	if len(fixture.reversal.entries) != 2 || fixture.reversal.entries[0] != entryID || fixture.reversal.entries[1] != entryID {
		t.Fatalf("compensation did not retry the same engine entry: %#v", fixture.reversal.entries)
	}
	sets, _ := fixture.posting.GetByParent(context.Background(), fixture.item.Envelope.EventID)
	if len(sets) != 1 || sets[0].Status != "FAILED" || !hasMemberStatus(sets[0].Members, "COMPENSATED") {
		t.Fatalf("compensation recovery set = %#v", sets)
	}
}

func TestUFISProcessorAllNotApplicableHasNoEngineSideEffects(t *testing.T) {
	fixture := newUFISFixture(t, []contracts.PostingPolicy{contracts.PostingPolicyIndependent, contracts.PostingPolicyAtomic},
		[]rules.Outcome{rules.OutcomeNotApplicable, rules.OutcomeNotApplicable}, 2, false)
	if err := fixture.processor.ProcessClaimed(context.Background(), fixture.item); err != nil {
		t.Fatal(err)
	}
	if fixture.lifecycle.item.Status != contracts.StatusNoFinancialImpact {
		t.Fatalf("parent status = %s", fixture.lifecycle.item.Status)
	}
	if len(fixture.engine.submitCount) != 0 || fixture.engineSubmitTotal() != 0 {
		t.Fatalf("NOT_APPLICABLE children reached engine: %#v", fixture.engine.submitCount)
	}
	if fixture.rules.saves != 2 {
		t.Fatalf("saved %d rule decisions, want one per derivative", fixture.rules.saves)
	}
}

func TestUFISProcessorTerminatesAfterRetryAttemptsExhausted(t *testing.T) {
	fixture := newUFISFixture(t, []contracts.PostingPolicy{contracts.PostingPolicyIndependent}, nil, 1, false)
	key := fixture.singleCommandKey(t)
	fixture.engine.submitResults[key] = []port.EngineResult{{Status: port.StatusRetryableFailure, FailureCode: "TEMP"}}
	fixture.item.RetryAttempt = fixture.processor.retryPolicy.MaxAttempts - 1

	if err := fixture.processor.ProcessClaimed(context.Background(), fixture.item); err != nil {
		t.Fatal(err)
	}
	if fixture.posting.status != contracts.StatusTerminalFailed {
		t.Fatalf("parent status = %s, want TERMINAL_FAILED", fixture.posting.status)
	}
	if !fixture.hasAttemptResult("RETRY_ATTEMPTS_EXHAUSTED") {
		t.Fatalf("attempt history did not record exhausted attempts: %#v", fixture.posting.attempts)
	}
	if fixture.engine.submitCount[key] != 1 {
		t.Fatalf("engine submissions = %d, want 1", fixture.engine.submitCount[key])
	}
}

func TestUFISProcessorTerminatesAfterRetryBudgetExhausted(t *testing.T) {
	fixture := newUFISFixture(t, []contracts.PostingPolicy{contracts.PostingPolicyIndependent}, nil, 1, false)
	key := fixture.singleCommandKey(t)
	fixture.engine.submitResults[key] = []port.EngineResult{{Status: port.StatusRetryableFailure, FailureCode: "TEMP"}}
	budget, err := reliability.NewRetryBudget(1, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if !budget.TryAcquire(time.Now()) {
		t.Fatal("could not pre-consume retry budget")
	}
	fixture.processor.retryBudget = budget

	if err := fixture.processor.ProcessClaimed(context.Background(), fixture.item); err != nil {
		t.Fatal(err)
	}
	if fixture.posting.status != contracts.StatusTerminalFailed {
		t.Fatalf("parent status = %s, want TERMINAL_FAILED", fixture.posting.status)
	}
	if !fixture.hasAttemptResult("RETRY_BUDGET_EXHAUSTED") {
		t.Fatalf("attempt history did not record exhausted budget: %#v", fixture.posting.attempts)
	}
}

func TestUFISProcessorCircuitBreakerBlocksSubmissionAndSchedulesRetry(t *testing.T) {
	fixture := newUFISFixture(t, []contracts.PostingPolicy{contracts.PostingPolicyIndependent}, nil, 1, false)
	key := fixture.singleCommandKey(t)
	breaker, err := reliability.NewCircuitBreaker(1, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	fixture.processor.circuit = breaker
	fixture.engine.submitResults[key] = []port.EngineResult{{Status: port.StatusRetryableFailure, FailureCode: "TEMP"}}

	if err := fixture.processor.ProcessClaimed(context.Background(), fixture.item); err != nil {
		t.Fatal(err)
	}
	if fixture.posting.status != contracts.StatusRetryWait {
		t.Fatalf("retryable failure parent status = %s, want RETRY_WAIT", fixture.posting.status)
	}
	if breaker.State() != reliability.CircuitOpen {
		t.Fatalf("circuit state = %s, want open", breaker.State())
	}
	if fixture.engine.submitCount[key] != 1 {
		t.Fatalf("first pass submissions = %d, want 1", fixture.engine.submitCount[key])
	}

	next := fixture.posting.reclaim(fixture.item, contracts.StatusProcessing)
	if err := fixture.processor.ProcessClaimed(context.Background(), next); err != nil {
		t.Fatal(err)
	}
	if fixture.engine.submitCount[key] != 1 {
		t.Fatalf("open circuit still submitted to engine: %d", fixture.engine.submitCount[key])
	}
	if fixture.posting.status != contracts.StatusRetryWait {
		t.Fatalf("open circuit parent status = %s, want RETRY_WAIT", fixture.posting.status)
	}
}

func TestUFISProcessorAtomicGroupCompensatesAfterRetryExhaustion(t *testing.T) {
	fixture := newUFISFixture(t, []contracts.PostingPolicy{contracts.PostingPolicyAtomic}, nil, 2, false)
	keys := fixture.commandKeys(t, 2)
	entryID := uuid.NewString()
	fixture.engine.submitResults[keys[0]] = []port.EngineResult{{Status: port.StatusPosted, EntryID: entryID}}
	fixture.engine.submitResults[keys[1]] = []port.EngineResult{{Status: port.StatusRetryableFailure, FailureCode: "TEMP"}}
	fixture.item.RetryAttempt = fixture.processor.retryPolicy.MaxAttempts - 1

	if err := fixture.processor.ProcessClaimed(context.Background(), fixture.item); err != nil {
		t.Fatal(err)
	}
	if len(fixture.reversal.entries) != 1 || fixture.reversal.entries[0] != entryID {
		t.Fatalf("compensated entries = %#v, want [%s]", fixture.reversal.entries, entryID)
	}
	if fixture.posting.status != contracts.StatusTerminalFailed {
		t.Fatalf("atomic exhaustion parent status = %s, want TERMINAL_FAILED", fixture.posting.status)
	}
	sets, err := fixture.posting.GetByParent(context.Background(), fixture.item.Envelope.EventID)
	if err != nil || len(sets) != 1 || sets[0].Status != "FAILED" {
		t.Fatalf("atomic exhaustion group = %#v, %v", sets, err)
	}
}

func TestUFISProcessorIndependentGroupFinishesAfterRetryExhaustion(t *testing.T) {
	fixture := newUFISFixture(t, []contracts.PostingPolicy{contracts.PostingPolicyIndependent}, nil, 2, false)
	keys := fixture.commandKeys(t, 2)
	fixture.engine.submitResults[keys[0]] = []port.EngineResult{{Status: port.StatusRetryableFailure, FailureCode: "TEMP"}}
	fixture.engine.submitResults[keys[1]] = []port.EngineResult{{Status: port.StatusPosted, EntryID: uuid.NewString()}}
	fixture.item.RetryAttempt = fixture.processor.retryPolicy.MaxAttempts - 1

	if err := fixture.processor.ProcessClaimed(context.Background(), fixture.item); err != nil {
		t.Fatal(err)
	}
	if fixture.engineSubmitTotal() != 2 {
		t.Fatalf("independent group submissions = %d, want 2", fixture.engineSubmitTotal())
	}
	if fixture.posting.status != contracts.StatusPartiallyPosted {
		t.Fatalf("independent exhaustion parent status = %s, want PARTIALLY_POSTED", fixture.posting.status)
	}
	sets, err := fixture.posting.GetByParent(context.Background(), fixture.item.Envelope.EventID)
	if err != nil || len(sets) != 1 {
		t.Fatalf("independent exhaustion group = %#v, %v", sets, err)
	}
	for _, member := range sets[0].Members {
		if member.Status == "PENDING" || member.Status == "SUBMITTED" {
			t.Fatalf("independent exhaustion left member in %s", member.Status)
		}
	}
}

func TestUFISProcessorCircuitBreakerStillEnforcesRetryAttemptLimit(t *testing.T) {
	fixture := newUFISFixture(t, []contracts.PostingPolicy{contracts.PostingPolicyIndependent}, nil, 1, false)
	key := fixture.singleCommandKey(t)
	breaker, err := reliability.NewCircuitBreaker(1, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	breaker.RecordFailure()
	fixture.processor.circuit = breaker
	fixture.item.RetryAttempt = fixture.processor.retryPolicy.MaxAttempts - 1

	if err := fixture.processor.ProcessClaimed(context.Background(), fixture.item); err != nil {
		t.Fatal(err)
	}
	if fixture.engine.submitCount[key] != 0 {
		t.Fatalf("open circuit submitted to engine %d times", fixture.engine.submitCount[key])
	}
	if fixture.posting.status != contracts.StatusTerminalFailed {
		t.Fatalf("open circuit exhaustion parent status = %s, want TERMINAL_FAILED", fixture.posting.status)
	}
	if !fixture.hasAttemptResult("RETRY_ATTEMPTS_EXHAUSTED") {
		t.Fatalf("attempt history did not record exhausted attempts: %#v", fixture.posting.attempts)
	}
}

func TestUFISProcessorCircuitBreakerStillEnforcesRetryBudget(t *testing.T) {
	fixture := newUFISFixture(t, []contracts.PostingPolicy{contracts.PostingPolicyIndependent}, nil, 1, false)
	key := fixture.singleCommandKey(t)
	breaker, err := reliability.NewCircuitBreaker(1, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	breaker.RecordFailure()
	budget, err := reliability.NewRetryBudget(1, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if !budget.TryAcquire(time.Now()) {
		t.Fatal("could not pre-consume retry budget")
	}
	fixture.processor.circuit = breaker
	fixture.processor.retryBudget = budget

	if err := fixture.processor.ProcessClaimed(context.Background(), fixture.item); err != nil {
		t.Fatal(err)
	}
	if fixture.engine.submitCount[key] != 0 {
		t.Fatalf("open circuit submitted to engine %d times", fixture.engine.submitCount[key])
	}
	if fixture.posting.status != contracts.StatusTerminalFailed {
		t.Fatalf("open circuit budget exhaustion parent status = %s, want TERMINAL_FAILED", fixture.posting.status)
	}
	if !fixture.hasAttemptResult("RETRY_BUDGET_EXHAUSTED") {
		t.Fatalf("attempt history did not record exhausted budget: %#v", fixture.posting.attempts)
	}
}

func TestUFISProcessorStatusLookupUnknownKeepsHalfOpenProbe(t *testing.T) {
	fixture := newUFISFixture(t, []contracts.PostingPolicy{contracts.PostingPolicyIndependent}, nil, 1, false)
	key := fixture.singleCommandKey(t)
	fixture.engine.submitResults[key] = []port.EngineResult{{Status: port.StatusInProgress}}
	if err := fixture.processor.ProcessClaimed(context.Background(), fixture.item); err != nil {
		t.Fatal(err)
	}
	if fixture.posting.status != contracts.StatusReconciliationRequired {
		t.Fatalf("ambiguous submission parent status = %s, want RECONCILIATION_REQUIRED", fixture.posting.status)
	}

	breaker, err := reliability.NewCircuitBreaker(1, 5*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	breaker.RecordFailure()
	fixture.processor.circuit = breaker
	time.Sleep(10 * time.Millisecond)
	if !breaker.Allow() {
		t.Fatal("half-open probe was not admitted")
	}
	fixture.engine.statusResults[key] = port.EngineResult{Status: port.StatusInProgress}
	next := fixture.posting.reclaim(fixture.item, contracts.StatusReconciliationRequired)
	if err := fixture.processor.ProcessClaimed(context.Background(), next); err != nil {
		t.Fatal(err)
	}
	if fixture.engine.submitCount[key] != 1 {
		t.Fatalf("half-open probe holder resubmitted through another path: %d", fixture.engine.submitCount[key])
	}
	if fixture.posting.status != contracts.StatusReconciliationRequired {
		t.Fatalf("status lookup unknown parent status = %s, want RECONCILIATION_REQUIRED", fixture.posting.status)
	}
	if breaker.Allow() {
		t.Fatal("status lookup path released a probe owned by an in-flight submission")
	}
}

func (f *ufisFixture) commandKeys(t *testing.T, count int) []string {
	t.Helper()
	plan, err := f.processor.planner.Plan(context.Background(), contracts.EconomicEvent{Envelope: f.item.Envelope})
	if err != nil {
		t.Fatal(err)
	}
	derived, err := derivation.NewService().Derive(context.Background(), contracts.EconomicEvent{Envelope: f.item.Envelope}, plan)
	if err != nil {
		t.Fatal(err)
	}
	if len(derived.Events) != 1 {
		t.Fatalf("derived events = %d, want 1", len(derived.Events))
	}
	keys := make([]string, count)
	for i := range keys {
		keys[i] = fmt.Sprintf("%s-draft-%d", derived.Events[0].SubIdempotencyKey, i+1)
	}
	return keys
}

func (f *ufisFixture) singleCommandKey(t *testing.T) string {
	t.Helper()
	return f.commandKeys(t, 1)[0]
}

func (f *ufisFixture) hasAttemptResult(status string) bool {
	for _, attempt := range f.posting.attempts {
		if attempt.ResultStatus == status {
			return true
		}
	}
	return false
}

func (f *ufisFixture) engineSubmitTotal() int {
	total := 0
	for _, count := range f.engine.submitCount {
		total += count
	}
	return total
}

var _ port.ReversalGateway = (*fakeUFISReversal)(nil)
