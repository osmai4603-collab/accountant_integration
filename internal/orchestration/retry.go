package orchestration

import (
	"time"

	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
	"github.com/osmai4603-collab/accountant_integration/internal/reliability"
)

// retryDecision is the shared outcome of applying the retry attempt limit and
// RetryBudget to both the legacy P2 pipeline and the UFIS P6 pipeline.
type retryDecision struct {
	exhausted   bool
	failureCode string
	nextRetryAt time.Time
}

func decideRetry(policy reliability.RetryPolicy, budget *reliability.RetryBudget, retryAttempt int, now time.Time) (retryDecision, error) {
	if retryAttempt+1 >= policy.MaxAttempts {
		return retryDecision{exhausted: true, failureCode: "RETRY_ATTEMPTS_EXHAUSTED"}, nil
	}
	if !budget.TryAcquire(now) {
		return retryDecision{exhausted: true, failureCode: "RETRY_BUDGET_EXHAUSTED"}, nil
	}
	nextRetryAt, err := policy.NextRetryAt(retryAttempt+1, now)
	if err != nil {
		return retryDecision{}, err
	}
	return retryDecision{nextRetryAt: nextRetryAt}, nil
}

// recordCircuitOutcome centralizes how engine results feed the shared circuit
// breaker. Status lookups and ambiguous outcomes deliberately leave the state
// unchanged so callers can release a half-open probe explicitly.
func recordCircuitOutcome(circuit *reliability.CircuitBreaker, result port.EngineResult, record bool) {
	if !record || circuit == nil {
		return
	}
	switch result.Status {
	case port.StatusPosted, port.StatusEngineRejected:
		circuit.RecordSuccess()
	case port.StatusRetryableFailure:
		circuit.RecordFailure()
	}
}
