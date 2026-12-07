package observability

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultMetricsCacheTTL bounds database-backed metrics staleness.
const DefaultMetricsCacheTTL = 10 * time.Second

type OperationalSnapshot struct {
	InboxDepth               map[string]int64
	OutboxDepth              map[string]int64
	DeadLetterDepth          int64
	StalledConvoyKeys        int64
	BlockedConvoyEvents      int64
	EventsReceivedPerSecond  float64
	ProcessingDurationSecond float64
	ReconciliationRuns       map[string]int64
	ReconciliationItems      map[string]int64
}

type MetricsSource interface {
	Snapshot(context.Context) (OperationalSnapshot, error)
}

// CachedMetricsSource caches operational snapshots and coalesces concurrent refreshes.
type CachedMetricsSource struct {
	source MetricsSource
	ttl    time.Duration

	mu        sync.Mutex
	snapshot  OperationalSnapshot
	expiresAt time.Time
	inFlight  *metricsSnapshotCall
}

type metricsSnapshotCall struct {
	done     chan struct{}
	snapshot OperationalSnapshot
	err      error
}

// NewCachedMetricsSource creates a cache with a positive TTL and configured source.
func NewCachedMetricsSource(source MetricsSource, ttl time.Duration) (*CachedMetricsSource, error) {
	if source == nil {
		return nil, errors.New("metrics source is not configured")
	}
	if ttl <= 0 {
		return nil, errors.New("metrics cache TTL must be positive")
	}
	return &CachedMetricsSource{source: source, ttl: ttl}, nil
}

func (s *CachedMetricsSource) Snapshot(ctx context.Context) (OperationalSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return OperationalSnapshot{}, err
	}

	s.mu.Lock()
	if time.Now().Before(s.expiresAt) {
		snapshot := cloneOperationalSnapshot(s.snapshot)
		s.mu.Unlock()
		return snapshot, nil
	}
	if call := s.inFlight; call != nil {
		s.mu.Unlock()
		select {
		case <-call.done:
			return cloneOperationalSnapshot(call.snapshot), call.err
		case <-ctx.Done():
			return OperationalSnapshot{}, ctx.Err()
		}
	}

	call := &metricsSnapshotCall{done: make(chan struct{})}
	s.inFlight = call
	s.mu.Unlock()

	snapshot, err := s.source.Snapshot(ctx)
	if err == nil {
		snapshot = cloneOperationalSnapshot(snapshot)
	}

	s.mu.Lock()
	call.snapshot = snapshot
	call.err = err
	if err == nil {
		s.snapshot = cloneOperationalSnapshot(snapshot)
		s.expiresAt = time.Now().Add(s.ttl)
	}
	s.inFlight = nil
	close(call.done)
	s.mu.Unlock()

	if err != nil {
		return OperationalSnapshot{}, err
	}
	return cloneOperationalSnapshot(snapshot), nil
}

func cloneOperationalSnapshot(snapshot OperationalSnapshot) OperationalSnapshot {
	return OperationalSnapshot{
		InboxDepth:               cloneMetricValues(snapshot.InboxDepth),
		OutboxDepth:              cloneMetricValues(snapshot.OutboxDepth),
		DeadLetterDepth:          snapshot.DeadLetterDepth,
		StalledConvoyKeys:        snapshot.StalledConvoyKeys,
		BlockedConvoyEvents:      snapshot.BlockedConvoyEvents,
		EventsReceivedPerSecond:  snapshot.EventsReceivedPerSecond,
		ProcessingDurationSecond: snapshot.ProcessingDurationSecond,
		ReconciliationRuns:       cloneMetricValues(snapshot.ReconciliationRuns),
		ReconciliationItems:      cloneMetricValues(snapshot.ReconciliationItems),
	}
}

func cloneMetricValues(values map[string]int64) map[string]int64 {
	if values == nil {
		return nil
	}
	clone := make(map[string]int64, len(values))
	for key, value := range values {
		clone[key] = value
	}
	return clone
}

type ReplicaSnapshot struct {
	CircuitBreakerState string
	RetryBudgetUsed     int
	RetryBudgetLimit    int
}

func MetricsHandler(source MetricsSource, replica func() ReplicaSnapshot) http.Handler {
	if source == nil {
		return metricsHandler(source, replica)
	}
	return metricsHandler(&CachedMetricsSource{source: source, ttl: DefaultMetricsCacheTTL}, replica)
}

// MetricsHandlerWithTTL creates a metrics handler with a configurable operational cache TTL.
func MetricsHandlerWithTTL(source MetricsSource, replica func() ReplicaSnapshot, ttl time.Duration) (http.Handler, error) {
	cachedSource, err := NewCachedMetricsSource(source, ttl)
	if err != nil {
		return nil, err
	}
	return metricsHandler(cachedSource, replica), nil
}

func metricsHandler(source MetricsSource, replica func() ReplicaSnapshot) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if source == nil {
			http.Error(w, "metrics source is not configured", http.StatusServiceUnavailable)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		snapshot, err := source.Snapshot(ctx)
		if err != nil {
			slog.Error("failed to collect operational metrics", "error", err)
			http.Error(w, "metrics are temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		writeGauge(w, "accountant_integration_events_received_per_second", "Average inbound events per second over the last five minutes.", snapshot.EventsReceivedPerSecond)
		writeGauge(w, "accountant_integration_processing_duration_seconds", "Average completed processing-attempt duration over the last five minutes.", snapshot.ProcessingDurationSecond)
		writeLabeledGauge(w, "accountant_integration_inbox_depth", "Inbox rows by lifecycle status.", snapshot.InboxDepth)
		writeLabeledGauge(w, "accountant_integration_outbox_depth", "Outbox rows by delivery status.", snapshot.OutboxDepth)
		writeGauge(w, "accountant_integration_dead_letter_depth", "Total dead-letter rows.", float64(snapshot.DeadLetterDepth))
		writeGauge(w, "accountant_integration_stalled_convoy_keys", "Ordering keys whose head event is stuck in TERMINAL_FAILED/ENGINE_REJECTED/RECONCILIATION_REQUIRED with waiting followers.", float64(snapshot.StalledConvoyKeys))
		writeGauge(w, "accountant_integration_blocked_convoy_events", "Inbox events blocked behind a stalled convoy head.", float64(snapshot.BlockedConvoyEvents))
		writeLabeledGauge(w, "accountant_integration_reconciliation_runs", "Reconciliation runs by result status.", snapshot.ReconciliationRuns)
		writeLabeledGauge(w, "accountant_integration_reconciliation_items", "Reconciliation items by resolution status.", snapshot.ReconciliationItems)
		if replica != nil {
			state := replica()
			for _, breakerState := range []string{"closed", "open", "half_open"} {
				value := 0.0
				if state.CircuitBreakerState == breakerState {
					value = 1
				}
				fmt.Fprintf(w, "accountant_integration_circuit_breaker_state{state=%q} %s\n", breakerState, strconv.FormatFloat(value, 'f', -1, 64))
			}
			writeGauge(w, "accountant_integration_retry_budget_used", "Retries used in this process-local budget window.", float64(state.RetryBudgetUsed))
			writeGauge(w, "accountant_integration_retry_budget_limit", "Configured retry limit for this process-local budget window.", float64(state.RetryBudgetLimit))
		}
	})
}

func writeGauge(w http.ResponseWriter, name, help string, value float64) {
	fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s gauge\n%s %s\n",
		name, help, name, name, strconv.FormatFloat(value, 'f', -1, 64))
}

func writeLabeledGauge(w http.ResponseWriter, name, help string, values map[string]int64) {
	fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s gauge\n", name, help, name)
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		fmt.Fprintf(w, "%s{status=%q} %d\n", name, escapeLabel(key), values[key])
	}
}

func escapeLabel(value string) string {
	return strings.NewReplacer(`\`, `\\`, "\n", `\n`, `"`, `\"`).Replace(value)
}
