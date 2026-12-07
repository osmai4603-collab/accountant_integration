package orchestration

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
	"github.com/osmai4603-collab/accountant_integration/internal/reliability"
)

var errEngineStatusInProgress = errors.New("engine command is still in progress")

// submitWithCircuit centralizes circuit permission, submission timeout, and
// probe release for ambiguous submission outcomes.
func submitWithCircuit(ctx context.Context, circuit *reliability.CircuitBreaker, engine port.EngineGateway, timeout time.Duration, cmd port.EngineCommand) (port.EngineResult, error, bool) {
	if circuit == nil || !circuit.Allow() {
		return port.EngineResult{}, nil, false
	}
	submitCtx, cancel := context.WithTimeout(ctx, timeout)
	result, submitErr := engine.Submit(submitCtx, cmd)
	cancel()
	if errors.Is(submitErr, context.DeadlineExceeded) ||
		errors.Is(submitErr, context.Canceled) ||
		result.Status == port.StatusInProgress ||
		result.Status == "" {
		circuit.ReleaseProbe()
	}
	return result, submitErr, true
}

// lookupStatusWithTimeout centralizes status lookup timeout and classifies an
// in-progress status as an explicit reconciliation condition.
func lookupStatusWithTimeout(ctx context.Context, engine port.EngineStatusReader, timeout time.Duration, companyID uuid.UUID, source, key string) (port.EngineResult, error) {
	lookupCtx, cancel := context.WithTimeout(ctx, timeout)
	result, lookupErr := engine.GetStatus(lookupCtx, companyID, source, key)
	cancel()
	if lookupErr == nil && result.Status == port.StatusInProgress {
		return result, errEngineStatusInProgress
	}
	return result, lookupErr
}
