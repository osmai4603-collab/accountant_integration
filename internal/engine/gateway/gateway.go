// Package gateway is the ONLY production package in accountant_integration
// permitted to import github.com/osmai4603-collab/accountant_engine public
// packages (§15.1). It acts as an Anti-Corruption Layer (ACL) and owns the
// complete in-process engine runtime: the engine storage adapter, the
// sdk.Engine, and their lifecycle. Application services depend on the
// port.EngineGateway, port.EngineStatusReader, and port.ReversalGateway
// interfaces defined in internal/engine/port; composition roots may import this
// package to construct the adapter.
//
// Test-only fixtures may construct sdk.Engine directly to exercise the real
// engine against PostgreSQL (for example cmd/api/p2_e2e_integration_test.go
// and tests/testsupport). Those are intentional test exceptions, not production
// wiring.
package gateway

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/events"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accountant_engine/pkg/sdk"
	publicapplication "github.com/osmai4603-collab/accountant_engine/pkg/spi/application"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
)

// HealthChecker is an optional port (e.g. the public PostgreSQL adapter's
// Ping) used because sdk.Engine intentionally does not expose Health/Ping.
type HealthChecker interface {
	Ping(ctx context.Context) error
}

// SDKGateway implements port.EngineGateway using an in-process sdk.Engine instance.
type SDKGateway struct {
	engine          sdk.Engine
	healthCheck     HealthChecker
	submissionLocks [64]sync.Mutex
}

// NewSDKGateway constructs a gateway wrapping an in-process sdk.Engine.
func NewSDKGateway(engine sdk.Engine, healthCheck HealthChecker) (*SDKGateway, error) {
	if engine == nil {
		return nil, errors.New("gateway: sdk.Engine is required")
	}
	return &SDKGateway{
		engine:      engine,
		healthCheck: healthCheck,
	}, nil
}

// Submit translates port.EngineCommand into an AccountingEvent with a ready
// JournalDraft and submits it to Engine.Events().ProcessEvent.
func (g *SDKGateway) Submit(ctx context.Context, cmd port.EngineCommand) (port.EngineResult, error) {
	lockKey := strings.Join([]string{cmd.CompanyID.String(), strings.TrimSpace(cmd.LedgerID),
		strings.TrimSpace(cmd.SourceSystem), strings.TrimSpace(cmd.IdempotencyKey)}, "\x00")
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(lockKey))
	lock := &g.submissionLocks[hash.Sum32()%uint32(len(g.submissionLocks))]
	lock.Lock()
	defer lock.Unlock()

	if err := validateCommand(cmd); err != nil {
		return port.EngineResult{
			Status:       port.StatusEngineRejected,
			FailureClass: "validation",
			Message:      err.Error(),
		}, err
	}

	companyID := types.CompanyID(cmd.CompanyID)
	principal := publicapplication.Principal{
		ActorID:    cmd.ActorID,
		TenantID:   cmd.TenantID,
		CompanyIDs: []types.CompanyID{companyID},
	}
	ctx = publicapplication.WithPrincipal(ctx, principal)

	draft, err := buildJournalDraft(cmd, companyID)
	if err != nil {
		return port.EngineResult{
			Status:       port.StatusEngineRejected,
			FailureClass: "validation",
			Message:      err.Error(),
		}, err
	}
	event := events.AccountingEvent{
		EventID:        cmd.EventID,
		EventType:      cmd.EventType,
		CompanyID:      companyID,
		CorrelationID:  cmd.CorrelationID,
		SourceSystem:   cmd.SourceSystem,
		LedgerID:       cmd.LedgerID,
		EffectiveDate:  cmd.EffectiveAt,
		IdempotencyKey: cmd.IdempotencyKey,
		JournalDraft:   &draft,
	}

	entry, err := g.engine.Events().ProcessEvent(ctx, event)
	if err != nil {
		return classifyEngineError(err), err
	}

	return port.EngineResult{
		Status:      port.StatusPosted,
		EntryID:     uuid.UUID(entry.ID).String(),
		EntryNumber: entry.EntryNumber,
		Amount:      postedEntryAmount(entry),
		Currency:    postedEntryCurrency(entry),
	}, nil
}

// ReverseEntry compensates a posted engine entry. SDK ReverseEntry does not
// accept a caller idempotency key, so an ambiguous/error result is resolved by
// reading the original and its ReversedByID before returning. Engine-level
// uniqueness prevents a second reversal of the same original.
func (g *SDKGateway) ReverseEntry(ctx context.Context, cmd port.ReverseCommand) (port.EngineResult, error) {
	if g == nil || g.engine == nil || cmd.CompanyID == uuid.Nil || strings.TrimSpace(cmd.EntryID) == "" ||
		strings.TrimSpace(cmd.Reason) == "" || strings.TrimSpace(cmd.ActorID) == "" || strings.TrimSpace(cmd.TenantID) == "" {
		return port.EngineResult{Status: port.StatusEngineRejected, FailureClass: "validation", Message: "company, entry, reason, tenant, and actor are required"}, errors.New("gateway: invalid reversal request")
	}
	originalID, err := uuid.Parse(cmd.EntryID)
	if err != nil {
		return port.EngineResult{Status: port.StatusEngineRejected, FailureClass: "validation", Message: "entry id is invalid"}, err
	}
	principal := publicapplication.Principal{
		ActorID:    strings.TrimSpace(cmd.ActorID),
		TenantID:   strings.TrimSpace(cmd.TenantID),
		CompanyIDs: []types.CompanyID{types.CompanyID(cmd.CompanyID)},
	}
	ctx = publicapplication.WithPrincipal(ctx, principal)

	reversed, reverseErr := g.engine.Ledger().ReverseEntry(ctx, types.CompanyID(cmd.CompanyID), types.JournalEntryID(originalID), cmd.Reason)
	if reverseErr == nil {
		return port.EngineResult{Status: port.StatusPosted, EntryID: reversed.ID.String()}, nil
	}
	original, getErr := g.engine.Ledger().GetEntry(ctx, types.CompanyID(cmd.CompanyID), types.JournalEntryID(originalID))
	if getErr != nil {
		return port.EngineResult{Status: port.StatusInProgress, FailureClass: "reconciliation", Message: "reversal outcome is unknown"}, errors.Join(reverseErr, getErr)
	}
	if original.ReversedByID == nil {
		return port.EngineResult{Status: port.StatusEngineRejected, FailureClass: "engine", Message: "original entry was not reversed"}, reverseErr
	}
	reversal, getErr := g.engine.Ledger().GetEntry(ctx, types.CompanyID(cmd.CompanyID), *original.ReversedByID)
	if getErr != nil {
		return port.EngineResult{Status: port.StatusInProgress, FailureClass: "reconciliation", Message: "reversal exists but could not be loaded"}, getErr
	}
	return port.EngineResult{Status: port.StatusPosted, EntryID: reversal.ID.String()}, nil
}

// GetStatus queries the engine's public read-only event status projection.
// It never reaches into engine storage ports.
func (g *SDKGateway) GetStatus(ctx context.Context, companyID uuid.UUID, sourceSystem, idempotencyKey string) (port.EngineResult, error) {
	if g == nil || g.engine == nil || g.engine.Events() == nil {
		return port.EngineResult{}, errors.New("gateway: engine status service is not configured")
	}
	if companyID == uuid.Nil || strings.TrimSpace(idempotencyKey) == "" {
		return port.EngineResult{}, errors.New("gateway: companyID and idempotencyKey are required")
	}
	status, err := g.engine.Events().GetEventStatus(ctx, sdk.EventStatusQuery{
		CompanyID:      types.CompanyID(companyID),
		SourceSystem:   sourceSystem,
		IdempotencyKey: idempotencyKey,
	})
	if err != nil {
		if errors.Is(err, sdk.ErrIdempotencyRecordNotFound) || errors.Is(err, publicapplication.ErrNotFound) {
			return port.EngineResult{}, fmt.Errorf("%w: %v", port.ErrStatusNotFound, err)
		}
		return port.EngineResult{}, fmt.Errorf("gateway: lookup ingestion status: %w", err)
	}
	result := port.EngineResult{FailureClass: status.FailureClass, Message: status.FailureReason}
	switch status.Status {
	case sdk.IngestionStatusCompleted:
		result.Status = port.StatusPosted
		result.EntryID = uuid.UUID(status.EntryID).String()
	case sdk.IngestionStatusStarted:
		result.Status = port.StatusInProgress
	case sdk.IngestionStatusRetryableFailure:
		result.Status = port.StatusRetryableFailure
	case sdk.IngestionStatusTerminalFailure:
		result.Status = port.StatusEngineRejected
	default:
		return port.EngineResult{}, fmt.Errorf("gateway: unknown ingestion status %q", status.Status)
	}
	return result, nil
}

// HealthCheck verifies engine storage readiness when a HealthChecker is provided.
func (g *SDKGateway) HealthCheck(ctx context.Context) error {
	if g.healthCheck == nil {
		return nil
	}
	return g.healthCheck.Ping(ctx)
}
