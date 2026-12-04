package observability

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type testMetricsSource struct {
	snapshot OperationalSnapshot
	err      error
}

func (s testMetricsSource) Snapshot(context.Context) (OperationalSnapshot, error) {
	return s.snapshot, s.err
}

func TestMetricsHandlerExportsOperationalAndReplicaMetrics(t *testing.T) {
	handler := MetricsHandler(testMetricsSource{snapshot: OperationalSnapshot{
		InboxDepth:               map[string]int64{"QUEUED": 3},
		OutboxDepth:              map[string]int64{"PENDING": 2},
		DeadLetterDepth:          1,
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
		`accountant_integration_circuit_breaker_state{state="open"} 1`,
		`accountant_integration_retry_budget_used 7`,
		`accountant_integration_reconciliation_runs{status="COMPLETED"} 4`,
	} {
		if !strings.Contains(recorder.Body.String(), want) {
			t.Errorf("metrics output missing %q:\n%s", want, recorder.Body.String())
		}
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
