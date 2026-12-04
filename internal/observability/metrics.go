package observability

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

type OperationalSnapshot struct {
	InboxDepth               map[string]int64
	OutboxDepth              map[string]int64
	DeadLetterDepth          int64
	EventsReceivedPerSecond  float64
	ProcessingDurationSecond float64
	ReconciliationRuns       map[string]int64
	ReconciliationItems      map[string]int64
}

type MetricsSource interface {
	Snapshot(context.Context) (OperationalSnapshot, error)
}

type ReplicaSnapshot struct {
	CircuitBreakerState string
	RetryBudgetUsed     int
	RetryBudgetLimit    int
}

func MetricsHandler(source MetricsSource, replica func() ReplicaSnapshot) http.Handler {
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
