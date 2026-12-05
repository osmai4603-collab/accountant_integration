package gateway

import (
	"context"
	"errors"

	"github.com/osmai4603-collab/accountant_engine/pkg/sdk"
	publicapplication "github.com/osmai4603-collab/accountant_engine/pkg/spi/application"
)

var ErrStatusNotFound = errors.New("gateway: engine status not found")

func classifyEngineError(err error) EngineResult {
	switch {
	case errors.Is(err, sdk.ErrIdempotencyInProgress):
		return EngineResult{Status: StatusInProgress, FailureCode: "idempotency_in_progress", Message: err.Error()}
	case errors.Is(err, sdk.ErrIdempotencyKeyConflict):
		return EngineResult{Status: StatusEngineRejected, FailureClass: "terminal", FailureCode: "idempotency_key_conflict", Message: err.Error()}
	case errors.Is(err, sdk.ErrIdempotencyTerminalFailure):
		return EngineResult{Status: StatusEngineRejected, FailureClass: "terminal", FailureCode: "idempotency_terminal_failure", Message: err.Error()}
	case errors.Is(err, publicapplication.ErrDependencyUnavailable), errors.Is(err, context.DeadlineExceeded):
		return EngineResult{Status: StatusRetryableFailure, FailureClass: "transient", FailureCode: "dependency_unavailable", Message: err.Error()}
	default:
		return EngineResult{Status: StatusEngineRejected, FailureClass: "terminal", FailureCode: "engine_rejected", Message: err.Error()}
	}
}
