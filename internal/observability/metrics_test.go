package observability

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type testMetricsSource struct {
	snapshot OperationalSnapshot
	err      error
}

func (s testMetricsSource) Snapshot(context.Context) (OperationalSnapshot, error) {
	return s.snapshot, s.err
}

type countingMetricsSource struct {
	calls    atomic.Int32
	snapshot OperationalSnapshot
}

func (s *countingMetricsSource) Snapshot(context.Context) (OperationalSnapshot, error) {
	s.calls.Add(1)
	return s.snapshot, nil
}

type blockingMetricsSource struct {
	calls    atomic.Int32
	started  chan struct{}
	release  chan struct{}
	snapshot OperationalSnapshot
}

func (s *blockingMetricsSource) Snapshot(ctx context.Context) (OperationalSnapshot, error) {
	if s.calls.Add(1) == 1 {
		close(s.started)
	}
	select {
	case <-s.release:
		return s.snapshot, nil
	case <-ctx.Done():
		return OperationalSnapshot{}, ctx.Err()
	}
}

func TestMetricsHandlerExportsOperationalAndReplicaMetrics(t *testing.T) {
	handler := MetricsHandler(testMetricsSource{snapshot: OperationalSnapshot{
		InboxDepth:               map[string]int64{"QUEUED": 3},
		OutboxDepth:              map[string]int64{"PENDING": 2},
		DeadLetterDepth:          1,
		StalledConvoyKeys:        2,
		BlockedConvoyEvents:      5,
		EventsReceivedPerSecond:  0.4,
		ProcessingDurationSecond: 1.5,
		ReconciliationRuns:       map[string]int64{"COMPLETED": 4},
		ReconciliationItems:      map[string]int64{"OPEN": 2},
	}}, func() ReplicaSnapshot {
		return ReplicaSnapshot{CircuitBreakerState: "open", RetryBudgetUsed: 7, RetryBudgetLimit: 100}
	})
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	for _, want := range []string{
		`accountant_integration_inbox_depth{status="QUEUED"} 3`,
		`accountant_integration_outbox_depth{status="PENDING"} 2`,
		`accountant_integration_dead_letter_depth 1`,
		`accountant_integration_stalled_convoy_keys 2`,
		`accountant_integration_blocked_convoy_events 5`,
		`accountant_integration_circuit_breaker_state{state="open"} 1`,
		`accountant_integration_retry_budget_used 7`,
		`accountant_integration_reconciliation_runs{status="COMPLETED"} 4`,
	} {
		if !strings.Contains(recorder.Body.String(), want) {
			t.Errorf("metrics output missing %q:\n%s", want, recorder.Body.String())
		}
	}
}

func TestCachedMetricsSourceCachesSnapshotsAndCopiesMaps(t *testing.T) {
	source := &countingMetricsSource{snapshot: OperationalSnapshot{
		InboxDepth: map[string]int64{"QUEUED": 3},
	}}
	cached, err := NewCachedMetricsSource(source, time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	first, err := cached.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	first.InboxDepth["QUEUED"] = 99
	second, err := cached.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if source.calls.Load() != 1 {
		t.Fatalf("source calls = %d, want 1", source.calls.Load())
	}
	if second.InboxDepth["QUEUED"] != 3 {
		t.Fatalf("cached inbox depth = %d, want 3", second.InboxDepth["QUEUED"])
	}
}

func TestCachedMetricsSourceCoalescesConcurrentRequests(t *testing.T) {
	const requests = 32
	source := &blockingMetricsSource{
		started: make(chan struct{}),
		release: make(chan struct{}),
		snapshot: OperationalSnapshot{
			DeadLetterDepth: 7,
		},
	}
	cached, err := NewCachedMetricsSource(source, time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	var ready sync.WaitGroup
	var completed sync.WaitGroup
	ready.Add(requests)
	completed.Add(requests)
	for range requests {
		go func() {
			defer completed.Done()
			ready.Done()
			<-start
			snapshot, snapshotErr := cached.Snapshot(context.Background())
			if snapshotErr != nil {
				t.Errorf("Snapshot() error = %v", snapshotErr)
				return
			}
			if snapshot.DeadLetterDepth != 7 {
				t.Errorf("dead-letter depth = %d, want 7", snapshot.DeadLetterDepth)
			}
		}()
	}
	ready.Wait()
	close(start)
	<-source.started
	close(source.release)
	completed.Wait()

	if source.calls.Load() != 1 {
		t.Fatalf("source calls = %d, want 1", source.calls.Load())
	}
}

func TestCachedMetricsSourceRefreshesAfterTTL(t *testing.T) {
	source := &countingMetricsSource{}
	cached, err := NewCachedMetricsSource(source, 10*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := cached.Snapshot(context.Background()); err != nil {
			t.Fatal(err)
		}
		if source.calls.Load() == 1 {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if source.calls.Load() != 2 {
		t.Fatalf("source calls = %d, want 2 after TTL expiry", source.calls.Load())
	}
}

func TestMetricsHandlerWithTTLRefreshesReplicaSnapshotEveryRequest(t *testing.T) {
	source := &countingMetricsSource{}
	var replicaCalls atomic.Int32
	handler, err := MetricsHandlerWithTTL(source, func() ReplicaSnapshot {
		if replicaCalls.Add(1) == 1 {
			return ReplicaSnapshot{CircuitBreakerState: "closed"}
		}
		return ReplicaSnapshot{CircuitBreakerState: "open"}
	}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		`accountant_integration_circuit_breaker_state{state="closed"} 1`,
		`accountant_integration_circuit_breaker_state{state="open"} 1`,
	} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", recorder.Code)
		}
		if !strings.Contains(recorder.Body.String(), want) {
			t.Errorf("metrics output missing fresh replica metric %q:\n%s", want, recorder.Body.String())
		}
	}
	if source.calls.Load() != 1 {
		t.Fatalf("metrics source calls = %d, want 1", source.calls.Load())
	}
	if replicaCalls.Load() != 2 {
		t.Fatalf("replica calls = %d, want 2", replicaCalls.Load())
	}
}

func TestNewCachedMetricsSourceRejectsInvalidConfiguration(t *testing.T) {
	source := &countingMetricsSource{}
	for _, test := range []struct {
		name   string
		source MetricsSource
		ttl    time.Duration
	}{
		{name: "nil source", ttl: time.Second},
		{name: "zero TTL", source: source},
		{name: "negative TTL", source: source, ttl: -time.Second},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := NewCachedMetricsSource(test.source, test.ttl); err == nil {
				t.Fatal("NewCachedMetricsSource() error = nil, want configuration error")
			}
		})
	}
}

func TestMetricsHandlerSurfacesCollectionFailures(t *testing.T) {
	recorder := httptest.NewRecorder()
	MetricsHandler(testMetricsSource{err: errors.New("db unavailable")}, nil).
		ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", recorder.Code)
	}
}
