package gateway

import (
	"context"
	"errors"

	"github.com/osmai4603-collab/accountant_engine/pkg/sdk"
	publicapplication "github.com/osmai4603-collab/accountant_engine/pkg/spi/application"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
)

func classifyEngineError(err error) port.EngineResult {
	switch {
	case errors.Is(err, sdk.ErrIdempotencyInProgress):
		return port.EngineResult{Status: port.StatusInProgress, FailureCode: "idempotency_in_progress", Message: err.Error()}
	case errors.Is(err, sdk.ErrIdempotencyKeyConflict):
		return port.EngineResult{Status: port.StatusEngineRejected, FailureClass: "terminal", FailureCode: "idempotency_key_conflict", Message: err.Error()}
	case errors.Is(err, sdk.ErrIdempotencyTerminalFailure):
		return port.EngineResult{Status: port.StatusEngineRejected, FailureClass: "terminal", FailureCode: "idempotency_terminal_failure", Message: err.Error()}
	case errors.Is(err, publicapplication.ErrDependencyUnavailable), errors.Is(err, context.DeadlineExceeded):
		return port.EngineResult{Status: port.StatusRetryableFailure, FailureClass: "transient", FailureCode: "dependency_unavailable", Message: err.Error()}
	default:
		return port.EngineResult{Status: port.StatusEngineRejected, FailureClass: "terminal", FailureCode: "engine_rejected", Message: err.Error()}
	}
}
