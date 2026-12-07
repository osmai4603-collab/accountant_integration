// Package port defines the stable submission boundary between integration
// application packages and the accountant_engine adapter.
package port

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// SubmissionStatus normalizes the engine's outcome for the orchestration layer.
type SubmissionStatus string

const (
	StatusPosted           SubmissionStatus = "POSTED"
	StatusInProgress       SubmissionStatus = "IN_PROGRESS"
	StatusRetryableFailure SubmissionStatus = "RETRYABLE_FAILURE"
	StatusEngineRejected   SubmissionStatus = "ENGINE_REJECTED"
)

// ErrStatusNotFound indicates that the engine has no durable result for a
// submission's idempotency key.
var ErrStatusNotFound = errors.New("gateway: engine status not found")

// DraftLine represents one balanced journal line produced by integration mapping.
type DraftLine struct {
	AccountID           uuid.UUID
	PartnerID           *uuid.UUID
	CostCenterID        *uuid.UUID
	ProjectID           *uuid.UUID
	SegmentID           *uuid.UUID
	BusinessUnitID      *uuid.UUID
	TransactionAmount   decimal.Decimal
	TransactionCurrency string
	ExchangeRate        decimal.Decimal
	FunctionalCurrency  string
	FunctionalDebit     decimal.Decimal
	FunctionalCredit    decimal.Decimal
}

// EngineCommand is the submission contract accepted by EngineGateway.
// It uses the JournalDraft path so dimensions and FX rates are preserved.
type EngineCommand struct {
	EventID             string
	EventType           string
	ActorID             string
	TenantID            string
	CompanyID           uuid.UUID
	LedgerID            string
	JournalID           uuid.UUID
	SourceSystem        string
	CorrelationID       string
	IdempotencyKey      string
	EffectiveAt         time.Time
	PostingAt           time.Time
	Description         string
	TransactionCurrency string
	ExchangeRate        decimal.Decimal
	ExchangeRateSource  string
	RateTimestamp       time.Time
	FunctionalCurrency  string
	Lines               []DraftLine
}

// EngineResult is the normalized response returned by EngineGateway.
type EngineResult struct {
	Status       SubmissionStatus
	EntryID      string
	EntryNumber  string
	Amount       decimal.Decimal
	Currency     string
	FailureClass string
	FailureCode  string
	Message      string
}

// ReverseCommand carries the trusted tenant and actor identity required to
// compensate a posted entry.
type ReverseCommand struct {
	CompanyID uuid.UUID
	EntryID   string
	Reason    string
	ActorID   string
	TenantID  string
}

// EngineStatusReader is the read-only status contract used by control-plane
// flows such as Check-Before-Replay. It is owned here so adapters (in-process
// gateway or an internal HTTP status client) can be swapped at composition
// time without leaking engine storage types.
type EngineStatusReader interface {
	GetStatus(ctx context.Context, companyID uuid.UUID, sourceSystem, idempotencyKey string) (EngineResult, error)
}

// EngineGateway defines the stable internal boundary to accountant_engine.
type EngineGateway interface {
	Submit(ctx context.Context, cmd EngineCommand) (EngineResult, error)
	EngineStatusReader
	HealthCheck(ctx context.Context) error
}

// ReversalGateway is an optional capability for compensation flows. Keeping
// it separate preserves existing gateway fakes and integrations.
type ReversalGateway interface {
	ReverseEntry(ctx context.Context, cmd ReverseCommand) (EngineResult, error)
}
