package reliability

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
)

var (
	ErrReplayNotAllowed     = errors.New("reliability: event is not eligible for replay")
	ErrReplayInProgress     = errors.New("reliability: engine submission is still in progress")
	ErrReplayUnknownStatus  = errors.New("reliability: engine status could not be confirmed")
	ErrReplayTargetNotFound = errors.New("reliability: scoped replay target not found")
)

type ReplayTarget struct {
	EventID        string
	TenantID       string
	CompanyID      uuid.UUID
	SourceSystem   string
	IdempotencyKey string
	Status         contracts.EventStatus
	Version        int64
	FencingToken   int64
}

type QueueReplayRequest struct {
	EventID           string
	TenantID          string
	CompanyID         uuid.UUID
	FromStatus        contracts.EventStatus
	ToStatus          contracts.EventStatus
	ExpectedVersion   int64
	FencingToken      int64
	NextRetryAt       *time.Time
	NewIdempotencyKey string
}

type ReplayStore interface {
	LoadReplayTarget(context.Context, string, uuid.UUID, string) (ReplayTarget, error)
	MarkReplayPosted(context.Context, ReplayTarget, port.EngineResult) error
	QueueReplay(context.Context, QueueReplayRequest) error
}

// EngineStatusReader remains an alias for the contract now owned by
// internal/engine/port, preserving existing callers while making the engine
// port the single source of truth.
type EngineStatusReader = port.EngineStatusReader

type ReplayService struct {
	store  ReplayStore
	engine port.EngineStatusReader
}

func NewReplayService(store ReplayStore, engine EngineStatusReader) (*ReplayService, error) {
	if store == nil || engine == nil {
		return nil, errors.New("reliability: replay store and engine status reader are required")
	}
	return &ReplayService{store: store, engine: engine}, nil
}

func (s *ReplayService) Replay(ctx context.Context, tenantID string, companyID uuid.UUID, eventID string) error {
	if strings.TrimSpace(tenantID) == "" || companyID == uuid.Nil || strings.TrimSpace(eventID) == "" {
		return ErrReplayNotAllowed
	}
	target, err := s.store.LoadReplayTarget(ctx, tenantID, companyID, eventID)
	if err != nil {
		return err
	}
	if target.Status != contracts.StatusTerminalFailed && target.Status != contracts.StatusEngineRejected && target.Status != contracts.StatusReconciliationRequired {
		return ErrReplayNotAllowed
	}
	result, err := s.engine.GetStatus(ctx, companyID, target.SourceSystem, target.IdempotencyKey)
	if err != nil && !errors.Is(err, port.ErrStatusNotFound) {
		return fmt.Errorf("reliability: check engine status before replay: %w", err)
	}
	if err == nil {
		switch result.Status {
		case port.StatusPosted:
			return s.store.MarkReplayPosted(ctx, target, result)
		case port.StatusInProgress:
			return ErrReplayInProgress
		case port.StatusRetryableFailure, port.StatusEngineRejected:
			// A human-authorized replay may follow a confirmed failure. The
			// repository rotates the key for a known permanent rejection.
		default:
			return ErrReplayUnknownStatus
		}
	}
	rotateKey := err == nil && result.Status == port.StatusEngineRejected
	if target.Status == contracts.StatusReconciliationRequired && err == nil && result.Status != port.StatusRetryableFailure {
		return ErrReplayUnknownStatus
	}
	to := contracts.StatusQueued
	var nextRetry *time.Time
	if target.Status == contracts.StatusReconciliationRequired {
		to = contracts.StatusRetryWait
		t := time.Now().UTC()
		nextRetry = &t
	}
	if err := contracts.ValidateTransition(target.Status, to); err != nil {
		return err
	}
	req := QueueReplayRequest{
		EventID:         target.EventID,
		TenantID:        target.TenantID,
		CompanyID:       target.CompanyID,
		FromStatus:      target.Status,
		ToStatus:        to,
		ExpectedVersion: target.Version,
		FencingToken:    target.FencingToken,
		NextRetryAt:     nextRetry,
	}
	if rotateKey {
		req.NewIdempotencyKey = target.IdempotencyKey + ":replay:" + uuid.NewString()
	}
	return s.store.QueueReplay(ctx, req)
}
