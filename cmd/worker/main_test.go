package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/config"
	"github.com/osmai4603-collab/accountant_integration/internal/connectors"
	"github.com/osmai4603-collab/accountant_integration/internal/ingestion"
	connectorpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/connectors"
	"github.com/osmai4603-collab/accountant_integration/internal/server"
)

type fakeOutboxBatchProcessor struct {
	results []outboxAttempt
	calls   int
	cancel  context.CancelFunc
}

type outboxAttempt struct {
	worked bool
	err    error
}

func (f *fakeOutboxBatchProcessor) ProcessOne(context.Context) (bool, error) {
	resultIndex := f.calls
	f.calls++
	if f.cancel != nil && resultIndex == 0 {
		f.cancel()
	}
	if resultIndex >= len(f.results) {
		return false, nil
	}
	return f.results[resultIndex].worked, f.results[resultIndex].err
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestWorkerHealthListenerFailsWhenStatusEndpointIsRequired(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()

	cfg := config.Config{
		WorkerHealthAddr:  occupied.Addr().String(),
		EngineStatusToken: "required-status-token",
	}
	listener, err := bindWorkerHealthListener(cfg)
	if listener != nil {
		listener.Close()
		t.Fatal("bindWorkerHealthListener() returned a listener for an occupied required status port")
	}
	if err == nil {
		t.Fatal("bindWorkerHealthListener() returned nil error for occupied required status port")
	}
}

func TestWorkerHealthListenerAllowsOptionalBindFailure(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()

	cfg := config.Config{WorkerHealthAddr: occupied.Addr().String()}
	listener, err := bindWorkerHealthListener(cfg)
	if listener != nil {
		listener.Close()
		t.Fatal("bindWorkerHealthListener() returned a listener for an occupied optional status port")
	}
	if err == nil {
		t.Fatal("bindWorkerHealthListener() returned nil error for occupied optional status port")
	}
}

func TestRunWorkerRuntimeCleansUpOnceOnPostInitializationError(t *testing.T) {
	cleanupCalls := 0
	cleanupErr := errors.New("cleanup failure")
	runtime := &workerRuntime{
		integrationPool: nil,
		cleanup: []server.CleanupFunc{
			func(context.Context) error {
				cleanupCalls++
				return cleanupErr
			},
		},
	}
	cfg := config.Config{ShutdownGrace: time.Second}

	err := runWorkerRuntime(context.Background(), cfg, discardLogger(), runtime)
	if err == nil {
		t.Fatal("runWorkerRuntime() returned nil, want post-initialization metrics error")
	}
	if !strings.Contains(err.Error(), "postgres metrics") {
		t.Fatalf("error = %v, want original metrics initialization error", err)
	}
	if !errors.Is(err, cleanupErr) {
		t.Fatalf("error = %v, want joined cleanup error", err)
	}
	if cleanupCalls != 1 {
		t.Fatalf("cleanup calls = %d, want 1", cleanupCalls)
	}
}

func TestRunWorkerRuntimeCleansUpOnceOnNormalShutdown(t *testing.T) {
	pool, err := pgxpool.New(context.Background(), "postgres://localhost:5432/unused?sslmode=disable")
	if err != nil {
		t.Fatalf("create lazy PostgreSQL pool: %v", err)
	}
	cleanupCalls := 0
	runtime := &workerRuntime{
		integrationPool: pool,
		cleanup: []server.CleanupFunc{
			func(context.Context) error {
				cleanupCalls++
				pool.Close()
				return nil
			},
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cfg := config.Config{
		ShutdownGrace:     time.Second,
		WorkerPollWait:    time.Second,
		WorkerConcurrency: 1,
	}

	if err := runWorkerRuntime(ctx, cfg, discardLogger(), runtime); err != nil {
		t.Fatalf("runWorkerRuntime() = %v, want clean shutdown", err)
	}
	if cleanupCalls != 1 {
		t.Fatalf("cleanup calls = %d, want 1", cleanupCalls)
	}
}

func TestApplyLedgerIDUsesValidatedDefaultLedger(t *testing.T) {
	raw := json.RawMessage(`{"tenant_id":"tenant","ledger_id":"","payload":{}}`)
	body, err := applyLedgerID(raw, "ledger-allowed")
	if err != nil {
		t.Fatal(err)
	}
	var event map[string]any
	if err := json.Unmarshal(body, &event); err != nil {
		t.Fatal(err)
	}
	if event["ledger_id"] != "ledger-allowed" {
		t.Fatalf("ledger_id=%v, want explicit allowed default", event["ledger_id"])
	}
}

func TestApplyLedgerIDRejectsNonObjectEvents(t *testing.T) {
	if _, err := applyLedgerID(json.RawMessage(`[]`), "ledger-allowed"); err == nil {
		t.Fatal("applyLedgerID() accepted a non-object event")
	}
}

func TestIngestionConnectorAcceptorConvertsVerifiedEdgeMessage(t *testing.T) {
	receivedAt := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	port := &captureInboundPort{}
	raw := connectors.RawInboundMessage{
		SourceSystem: "pos",
		Body:         []byte(`{"event_type":"commerce.sale.completed"}`),
		Timestamp:    "1765015200",
		Signature:    "signature-owned-by-connectors",
		Traceparent:  "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01",
		ReceivedAt:   receivedAt,
	}
	if err := ingestionConnectorAcceptor(port)(context.Background(), raw, "idem-1"); err != nil {
		t.Fatal(err)
	}
	if port.message.SourceSystem != raw.SourceSystem || string(port.message.Body) != string(raw.Body) ||
		port.message.Traceparent != raw.Traceparent || !port.message.ReceivedAt.Equal(raw.ReceivedAt) {
		t.Fatalf("converted message lost edge data: %#v", port.message)
	}
	if port.key != "idem-1" {
		t.Fatalf("idempotency key = %q, want idem-1", port.key)
	}
}

func TestIngestionConnectorAcceptorRequiresConfiguredPort(t *testing.T) {
	err := ingestionConnectorAcceptor(nil)(context.Background(), connectors.RawInboundMessage{}, "idem-1")
	if !errors.Is(err, ingestion.ErrInboundNotConfigured) {
		t.Fatalf("error = %v, want ErrInboundNotConfigured", err)
	}
}

type captureInboundPort struct {
	message ingestion.InboundMessage
	key     string
}

func (p *captureInboundPort) Accept(_ context.Context, message ingestion.InboundMessage, key string) (ingestion.AcceptResult, error) {
	p.message = message
	p.key = key
	return ingestion.AcceptResult{}, nil
}

func TestProcessOutboxBatchDrainsMultipleMessages(t *testing.T) {
	fake := &fakeOutboxBatchProcessor{results: []outboxAttempt{{worked: true}, {worked: true}, {worked: true}}}

	delivered := processOutboxBatch(context.Background(), discardLogger(), fake, 3)

	if delivered != 3 {
		t.Fatalf("delivered=%d, want 3", delivered)
	}
	if fake.calls != 3 {
		t.Fatalf("calls=%d, want 3", fake.calls)
	}
}

func TestProcessOutboxBatchContinuesAfterFailedAttempt(t *testing.T) {
	fake := &fakeOutboxBatchProcessor{results: []outboxAttempt{
		{worked: true, err: errors.New("publish failed")},
		{worked: true},
		{worked: false},
	}}

	delivered := processOutboxBatch(context.Background(), discardLogger(), fake, 10)

	if delivered != 1 {
		t.Fatalf("delivered=%d, want 1 successful delivery", delivered)
	}
	if fake.calls != 3 {
		t.Fatalf("calls=%d, want 3", fake.calls)
	}
}

func TestProcessOutboxBatchHonorsBatchLimit(t *testing.T) {
	fake := &fakeOutboxBatchProcessor{results: []outboxAttempt{{worked: true}, {worked: true}, {worked: true}}}

	delivered := processOutboxBatch(context.Background(), discardLogger(), fake, 2)

	if delivered != 2 {
		t.Fatalf("delivered=%d, want 2", delivered)
	}
	if fake.calls != 2 {
		t.Fatalf("calls=%d, want 2", fake.calls)
	}
}

func TestProcessOutboxBatchStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	fake := &fakeOutboxBatchProcessor{
		results: []outboxAttempt{{worked: true}, {worked: true}},
		cancel:  cancel,
	}

	delivered := processOutboxBatch(ctx, discardLogger(), fake, 10)

	if delivered != 0 {
		t.Fatalf("delivered=%d, want 0 after cancellation", delivered)
	}
	if fake.calls != 1 {
		t.Fatalf("calls=%d, want 1 before cancellation stops the loop", fake.calls)
	}
}

type blockingInboxProcessor struct {
	started chan struct{}
	release chan struct{}
}

func (p *blockingInboxProcessor) ProcessOne(context.Context) (bool, error) {
	close(p.started)
	<-p.release
	return false, nil
}

func TestOutboxBatchRunsWhileInboxBatchIsBlocked(t *testing.T) {
	inbox := &blockingInboxProcessor{started: make(chan struct{}), release: make(chan struct{})}
	outbox := &fakeOutboxBatchProcessor{results: []outboxAttempt{{worked: true}}}

	inboxDone := make(chan struct{})
	go func() {
		processInboxBatch(context.Background(), discardLogger(), inbox, 1)
		close(inboxDone)
	}()

	select {
	case <-inbox.started:
	case <-time.After(time.Second):
		t.Fatal("inbox batch did not start")
	}

	outboxDone := make(chan int, 1)
	go func() {
		outboxDone <- processOutboxBatch(context.Background(), discardLogger(), outbox, 1)
	}()

	select {
	case delivered := <-outboxDone:
		if delivered != 1 {
			t.Fatalf("delivered=%d, want 1", delivered)
		}
	case <-time.After(time.Second):
		t.Fatal("outbox batch was blocked by inbox processing")
	}

	close(inbox.release)
	<-inboxDone
}

type cancellableInboxProcessor struct {
	started chan struct{}
}

func (p *cancellableInboxProcessor) ProcessOne(ctx context.Context) (bool, error) {
	close(p.started)
	<-ctx.Done()
	return false, ctx.Err()
}

func TestWorkerInboxBatchStopsWhenGraceCancellationExpires(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	inbox := &cancellableInboxProcessor{started: make(chan struct{})}

	done := make(chan struct{})
	go func() {
		processInboxBatch(ctx, discardLogger(), inbox, 1)
		close(done)
	}()

	select {
	case <-inbox.started:
	case <-time.After(time.Second):
		t.Fatal("inbox batch did not start")
	}

	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("inbox batch did not stop after cancellation")
	}
}

type pullLeaseFake struct {
	owner    string
	claims   int
	releases int
	held     bool
}

func (f *pullLeaseFake) Claim(_ context.Context, _ uuid.UUID, owner string, _ time.Duration) (bool, error) {
	f.claims++
	if f.held {
		return false, nil
	}
	f.held = true
	f.owner = owner
	return true, nil
}

func (f *pullLeaseFake) Release(_ context.Context, _ uuid.UUID, owner string) error {
	if f.held && f.owner == owner {
		f.held = false
		f.releases++
	}
	return nil
}

type pullTestConnector struct {
	pulls int
}

func (c *pullTestConnector) Check(context.Context) error { return nil }
func (c *pullTestConnector) Pull(context.Context, json.RawMessage) (connectors.Batch, json.RawMessage, error) {
	c.pulls++
	return connectors.Batch{}, json.RawMessage(`{}`), nil
}

type checkpointStoreFake struct{}

func (*checkpointStoreFake) Load(context.Context, uuid.UUID) (json.RawMessage, error) {
	return json.RawMessage(`{}`), nil
}
func (*checkpointStoreFake) Save(context.Context, uuid.UUID, json.RawMessage, json.RawMessage) error {
	return nil
}

func TestSyncConnectorPullJobPreventsOverlappingExecution(t *testing.T) {
	systemID := uuid.New()
	store := &pullLeaseFake{}
	connector := &pullTestConnector{}
	runner, err := connectors.NewPullRunner(systemID, connector, &checkpointStoreFake{},
		func(context.Context, connectors.RawInboundMessage, string) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	job := connectorPullJob{source: "p15-pos", runner: runner, systemID: systemID, leases: store}

	syncConnectorPullJob(context.Background(), discardLogger(), job, "worker-a", time.Minute)
	if connector.pulls != 1 || store.claims != 1 || store.releases != 1 {
		t.Fatalf("first sync pulls=%d claims=%d releases=%d", connector.pulls, store.claims, store.releases)
	}

	store.held = true
	store.owner = "worker-b"
	syncConnectorPullJob(context.Background(), discardLogger(), job, "worker-a", time.Minute)
	if connector.pulls != 1 {
		t.Fatalf("overlapping sync ran again: pulls=%d", connector.pulls)
	}
}

type staticSecretResolver struct {
	err error
}

func (r staticSecretResolver) Resolve(context.Context, string) ([]byte, error) {
	return nil, r.err
}

func TestBuildConnectorPullJobsIsolatesBrokenConnector(t *testing.T) {
	brokenID := uuid.New()
	healthyID := uuid.New()
	active := []connectorpostgres.ActivePullConfig{
		{
			System: connectors.ConnectedSystem{
				ID:               brokenID,
				TenantID:         "tenant-1",
				CompanyID:        uuid.New(),
				SourceSystem:     "broken-pos",
				AllowedLedgerIDs: []string{"ledger-1"},
			},
			Settings: json.RawMessage(`{"base_url":"http://insecure.example.com","allowed_hosts":["insecure.example.com"],"require_https":false}`),
		},
		{
			System: connectors.ConnectedSystem{
				ID:               healthyID,
				TenantID:         "tenant-1",
				CompanyID:        uuid.New(),
				SourceSystem:     "healthy-pos",
				AllowedLedgerIDs: []string{"ledger-1"},
			},
			Settings: json.RawMessage(`{"base_url":"https://pos.example.com/events","allowed_hosts":["pos.example.com"],"require_https":true}`),
		},
	}

	jobs := buildConnectorPullJobsFromActive(
		context.Background(),
		config.Config{},
		active,
		&checkpointStoreFake{},
		func(context.Context, connectors.RawInboundMessage, string) error { return nil },
		&pullLeaseFake{},
		staticSecretResolver{err: errors.New("unused")},
		nil,
	)

	if len(jobs) != 1 {
		t.Fatalf("len(jobs)=%d, want 1 healthy job", len(jobs))
	}
	if jobs[0].source != "healthy-pos" || jobs[0].systemID != healthyID {
		t.Fatalf("got job %+v, want healthy-pos (%s)", jobs[0], healthyID)
	}
}

type atomicPullTestConnector struct {
	pulls atomic.Int32
}

func (c *atomicPullTestConnector) Check(context.Context) error { return nil }
func (c *atomicPullTestConnector) Pull(context.Context, json.RawMessage) (connectors.Batch, json.RawMessage, error) {
	c.pulls.Add(1)
	return connectors.Batch{}, json.RawMessage(`{}`), nil
}

func TestRunConnectorPullLoopPicksUpDynamicallyAddedConnector(t *testing.T) {
	systemID := uuid.New()
	store := &pullLeaseFake{}
	connector := &atomicPullTestConnector{}
	runner, err := connectors.NewPullRunner(systemID, connector, &checkpointStoreFake{},
		func(context.Context, connectors.RawInboundMessage, string) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	dynamicJob := connectorPullJob{source: "dynamic-pos", runner: runner, systemID: systemID, leases: store}

	var refreshed atomic.Int32
	var enabled atomic.Bool

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		runConnectorPullLoop(ctx, 5*time.Millisecond, "worker-a", time.Minute, discardLogger(), func(context.Context) ([]connectorPullJob, error) {
			refreshed.Add(1)
			if !enabled.Load() {
				return nil, nil
			}
			return []connectorPullJob{dynamicJob}, nil
		})
	}()

	deadline := time.After(2 * time.Second)
	for refreshed.Load() == 0 {
		select {
		case <-deadline:
			t.Fatal("initial refresh did not run")
		default:
			time.Sleep(time.Millisecond)
		}
	}

	enabled.Store(true)
	for connector.pulls.Load() == 0 {
		select {
		case <-deadline:
			t.Fatal("dynamically added connector was not picked up")
		default:
			time.Sleep(2 * time.Millisecond)
		}
	}

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("runConnectorPullLoop did not exit after cancellation")
	}
}
