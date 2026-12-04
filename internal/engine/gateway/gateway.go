// Package gateway is the ONLY package in accountant_integration permitted to
// import github.com/osmai4603-collab/accountant_engine/pkg/sdk and its public
// API/SPI packages (§15.1). It acts as an Anti-Corruption Layer (ACL).
package gateway

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/events"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accountant_engine/pkg/sdk"
	publicapplication "github.com/osmai4603-collab/accountant_engine/pkg/spi/application"
	publicevents "github.com/osmai4603-collab/accountant_engine/pkg/spi/events"
	"github.com/shopspring/decimal"
)

var ErrStatusNotFound = errors.New("gateway: engine status not found")

// SubmissionStatus normalizes the engine's outcome for the orchestration layer.
type SubmissionStatus string

const (
	StatusPosted           SubmissionStatus = "POSTED"
	StatusInProgress       SubmissionStatus = "IN_PROGRESS"
	StatusRetryableFailure SubmissionStatus = "RETRYABLE_FAILURE"
	StatusEngineRejected   SubmissionStatus = "ENGINE_REJECTED"
)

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

// EngineCommand is the ACL input submitted to EngineGateway.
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

// HealthChecker is an optional port (e.g. storage/postgres Adapter.Ping) used
// because sdk.Engine intentionally does not expose Health/Ping.
type HealthChecker interface {
	Ping(ctx context.Context) error
}

// EngineGateway defines the stable internal boundary to accountant_engine.
type EngineGateway interface {
	Submit(ctx context.Context, cmd EngineCommand) (EngineResult, error)
	GetStatus(ctx context.Context, companyID uuid.UUID, sourceSystem, idempotencyKey string) (EngineResult, error)
	HealthCheck(ctx context.Context) error
}

// ReversalGateway is an optional capability for compensation flows. Keeping
// it separate preserves existing P2/P4 gateway fakes and integrations.
type ReversalGateway interface {
	ReverseEntry(ctx context.Context, companyID uuid.UUID, entryID, reason string) (EngineResult, error)
}

// SDKGateway implements EngineGateway using an in-process sdk.Engine instance.
type SDKGateway struct {
	engine          sdk.Engine
	idemStore       publicevents.IdempotencyStore
	healthCheck     HealthChecker
	submissionLocks [64]sync.Mutex
}

// NewSDKGateway constructs a gateway wrapping an in-process sdk.Engine.
func NewSDKGateway(engine sdk.Engine, idemStore publicevents.IdempotencyStore, healthCheck HealthChecker) (*SDKGateway, error) {
	if engine == nil {
		return nil, errors.New("gateway: sdk.Engine is required")
	}
	return &SDKGateway{
		engine:      engine,
		idemStore:   idemStore,
		healthCheck: healthCheck,
	}, nil
}

// Submit translates EngineCommand into an AccountingEvent with a ready
// JournalDraft and submits it to Engine.Events().ProcessEvent.
func (g *SDKGateway) Submit(ctx context.Context, cmd EngineCommand) (EngineResult, error) {
	lockKey := strings.Join([]string{cmd.CompanyID.String(), strings.TrimSpace(cmd.LedgerID),
		strings.TrimSpace(cmd.SourceSystem), strings.TrimSpace(cmd.IdempotencyKey)}, "\x00")
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(lockKey))
	lock := &g.submissionLocks[hash.Sum32()%uint32(len(g.submissionLocks))]
	lock.Lock()
	defer lock.Unlock()

	if err := validateCommand(cmd); err != nil {
		return EngineResult{
			Status:       StatusEngineRejected,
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
		return EngineResult{
			Status:       StatusEngineRejected,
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

	return EngineResult{
		Status:      StatusPosted,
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
func (g *SDKGateway) ReverseEntry(ctx context.Context, companyID uuid.UUID, entryID, reason string) (EngineResult, error) {
	if g == nil || g.engine == nil || companyID == uuid.Nil || strings.TrimSpace(entryID) == "" || strings.TrimSpace(reason) == "" {
		return EngineResult{Status: StatusEngineRejected, FailureClass: "validation", Message: "company, entry, and reason are required"}, errors.New("gateway: invalid reversal request")
	}
	originalID, err := uuid.Parse(entryID)
	if err != nil {
		return EngineResult{Status: StatusEngineRejected, FailureClass: "validation", Message: "entry id is invalid"}, err
	}
	reversed, reverseErr := g.engine.Ledger().ReverseEntry(ctx, types.CompanyID(companyID), types.JournalEntryID(originalID), reason)
	if reverseErr == nil {
		return EngineResult{Status: StatusPosted, EntryID: reversed.ID.String()}, nil
	}
	original, getErr := g.engine.Ledger().GetEntry(ctx, types.CompanyID(companyID), types.JournalEntryID(originalID))
	if getErr != nil {
		return EngineResult{Status: StatusInProgress, FailureClass: "reconciliation", Message: "reversal outcome is unknown"}, errors.Join(reverseErr, getErr)
	}
	if original.ReversedByID == nil {
		return EngineResult{Status: StatusEngineRejected, FailureClass: "engine", Message: "original entry was not reversed"}, reverseErr
	}
	reversal, getErr := g.engine.Ledger().GetEntry(ctx, types.CompanyID(companyID), *original.ReversedByID)
	if getErr != nil {
		return EngineResult{Status: StatusInProgress, FailureClass: "reconciliation", Message: "reversal exists but could not be loaded"}, getErr
	}
	return EngineResult{Status: StatusPosted, EntryID: reversal.ID.String()}, nil
}

// GetStatus queries the engine's durable idempotency store because sdk.Engine
// does not expose a public GetStatus method.
func (g *SDKGateway) GetStatus(ctx context.Context, companyID uuid.UUID, sourceSystem, idempotencyKey string) (EngineResult, error) {
	return lookupStatus(ctx, g.idemStore, companyID, sourceSystem, idempotencyKey)
}

// StatusReader exposes the read-only engine status port to control-plane
// services without constructing or importing sdk.Engine.
type StatusReader struct{ idemStore publicevents.IdempotencyStore }

func NewStatusReader(store publicevents.IdempotencyStore) (*StatusReader, error) {
	if store == nil {
		return nil, errors.New("gateway: idempotency store is required for status lookup")
	}
	return &StatusReader{idemStore: store}, nil
}

func (r *StatusReader) GetStatus(ctx context.Context, companyID uuid.UUID, sourceSystem, idempotencyKey string) (EngineResult, error) {
	if r == nil {
		return EngineResult{}, errors.New("gateway: status reader is not configured")
	}
	return lookupStatus(ctx, r.idemStore, companyID, sourceSystem, idempotencyKey)
}

func lookupStatus(ctx context.Context, idemStore publicevents.IdempotencyStore, companyID uuid.UUID, sourceSystem, idempotencyKey string) (EngineResult, error) {
	if idemStore == nil {
		return EngineResult{}, errors.New("gateway: idempotency store is not configured for status lookup")
	}
	if companyID == uuid.Nil || strings.TrimSpace(idempotencyKey) == "" {
		return EngineResult{}, errors.New("gateway: companyID and idempotencyKey are required")
	}

	var (
		rec publicevents.Ingestion
		ok  bool
		err error
	)
	if scoped, isScoped := idemStore.(publicevents.ScopedIdempotencyStore); isScoped {
		rec, ok, err = scoped.GetPublicEventIngestionForSource(ctx, companyID, sourceSystem, idempotencyKey)
	} else {
		scopedKey := publicevents.ScopedIdempotencyKey(sourceSystem, idempotencyKey)
		rec, ok, err = idemStore.GetPublicEventIngestion(ctx, companyID, scopedKey)
	}
	if err != nil {
		if errors.Is(err, publicevents.ErrRecordNotFound) {
			return EngineResult{}, fmt.Errorf("%w: %v", ErrStatusNotFound, err)
		}
		return EngineResult{}, fmt.Errorf("gateway: lookup ingestion status: %w", err)
	}
	if !ok {
		return EngineResult{}, ErrStatusNotFound
	}

	switch publicevents.NormalizeStatus(rec.Status) {
	case publicevents.StatusCompleted:
		return EngineResult{
			Status:      StatusPosted,
			EntryID:     rec.EntryID.String(),
			EntryNumber: rec.Entry.EntryNumber,
			Amount:      postedEntryAmount(rec.Entry),
			Currency:    postedEntryCurrency(rec.Entry),
		}, nil
	case publicevents.StatusStarted:
		return EngineResult{Status: StatusInProgress}, nil
	case publicevents.StatusRetryableFailure:
		return EngineResult{
			Status:       StatusRetryableFailure,
			FailureClass: rec.FailureClass,
			Message:      rec.FailureReason,
		}, nil
	case publicevents.StatusTerminalFailure:
		return EngineResult{
			Status:       StatusEngineRejected,
			FailureClass: rec.FailureClass,
			Message:      rec.FailureReason,
		}, nil
	default:
		return EngineResult{}, fmt.Errorf("gateway: unknown ingestion status %q", rec.Status)
	}
}

func postedEntryAmount(entry journal.JournalEntry) decimal.Decimal {
	amount, _ := entryTotals(entry)
	return amount
}

func postedEntryCurrency(entry journal.JournalEntry) string {
	_, currency := entryTotals(entry)
	return currency
}

func entryTotals(entry journal.JournalEntry) (decimal.Decimal, string) {
	debitSide := false
	for _, line := range entry.Lines {
		if line.FunctionalDebit.Amount().IsPositive() {
			debitSide = true
			break
		}
	}
	var amount decimal.Decimal
	currency := ""
	for _, line := range entry.Lines {
		include := line.FunctionalDebit.Amount().IsPositive()
		if !debitSide {
			include = line.FunctionalCredit.Amount().IsPositive()
		}
		if !include {
			continue
		}
		lineCurrency := strings.TrimSpace(line.TransactionCurrency)
		if lineCurrency == "" {
			lineCurrency = line.TransactionAmount.Currency()
		}
		if currency != "" && lineCurrency != currency {
			return decimal.Zero, "MULTI"
		}
		currency = lineCurrency
		amount = amount.Add(line.TransactionAmount.Amount())
	}
	if currency == "" {
		currency = strings.TrimSpace(entry.TransactionCurrency)
	}
	return amount, currency
}

// HealthCheck verifies engine storage readiness when a HealthChecker is provided.
func (g *SDKGateway) HealthCheck(ctx context.Context) error {
	if g.healthCheck == nil {
		return nil
	}
	return g.healthCheck.Ping(ctx)
}

func validateCommand(cmd EngineCommand) error {
	if strings.TrimSpace(cmd.EventID) == "" {
		return errors.New("gateway: event_id is required")
	}
	if strings.TrimSpace(cmd.EventType) == "" {
		return errors.New("gateway: event_type is required")
	}
	if cmd.CompanyID == uuid.Nil {
		return errors.New("gateway: company_id is required")
	}
	if strings.TrimSpace(cmd.IdempotencyKey) == "" {
		return errors.New("gateway: idempotency_key is required")
	}
	if strings.TrimSpace(cmd.ActorID) == "" {
		return errors.New("gateway: actor_id is required")
	}
	if len(cmd.Lines) == 0 {
		return errors.New("gateway: at least one journal line is required")
	}
	return nil
}

func buildJournalDraft(cmd EngineCommand, companyID types.CompanyID) (journal.JournalEntry, error) {
	postingAt := cmd.PostingAt
	if postingAt.IsZero() {
		postingAt = cmd.EffectiveAt
	}
	entryIdentity := strings.Join([]string{
		strings.TrimSpace(cmd.LedgerID), strings.TrimSpace(cmd.SourceSystem),
		strings.TrimSpace(cmd.IdempotencyKey), strings.TrimSpace(cmd.EventID),
	}, "\x00")
	entryID := uuid.NewSHA1(uuid.UUID(companyID), []byte("accountant-integration:entry:"+entryIdentity))
	lines := make([]journal.EntryLine, 0, len(cmd.Lines))
	for i, l := range cmd.Lines {
		curr := strings.TrimSpace(l.TransactionCurrency)
		if curr == "" {
			curr = cmd.TransactionCurrency
		}
		functionalCurr := strings.TrimSpace(l.FunctionalCurrency)
		if functionalCurr == "" {
			functionalCurr = strings.TrimSpace(cmd.FunctionalCurrency)
		}
		if functionalCurr == "" {
			functionalCurr = curr
		}
		rate := l.ExchangeRate
		if rate.IsZero() {
			rate = cmd.ExchangeRate
		}
		if rate.IsZero() {
			rate = decimal.NewFromInt(1)
		}
		txAmount, err := types.NewMoney(l.TransactionAmount, curr)
		if err != nil {
			return journal.JournalEntry{}, fmt.Errorf("gateway: line %d transaction amount: %w", i, err)
		}
		funcDebit, err := types.NewMoney(l.FunctionalDebit, functionalCurr)
		if err != nil {
			return journal.JournalEntry{}, fmt.Errorf("gateway: line %d functional debit: %w", i, err)
		}
		funcCredit, err := types.NewMoney(l.FunctionalCredit, functionalCurr)
		if err != nil {
			return journal.JournalEntry{}, fmt.Errorf("gateway: line %d functional credit: %w", i, err)
		}
		lines = append(lines, journal.EntryLine{
			ID:                  types.JournalEntryLineID(uuid.NewSHA1(entryID, []byte(fmt.Sprintf("line:%d", i)))),
			AccountID:           types.AccountID(l.AccountID),
			PartnerID:           toID[types.PartnerID](l.PartnerID),
			CostCenterID:        toID[types.CostCenterID](l.CostCenterID),
			ProjectID:           toID[types.ProjectID](l.ProjectID),
			SegmentID:           toID[types.SegmentID](l.SegmentID),
			BusinessUnitID:      toID[types.BusinessUnitID](l.BusinessUnitID),
			TransactionAmount:   txAmount,
			TransactionCurrency: curr,
			ExchangeRate:        rate,
			FunctionalDebit:     funcDebit,
			FunctionalCredit:    funcCredit,
		})
	}

	return journal.JournalEntry{
		ID:                  types.JournalEntryID(entryID),
		CompanyID:           companyID,
		JournalID:           types.JournalID(cmd.JournalID),
		Status:              journal.EntryDraft,
		Classification:      journal.EntryClassRegular,
		EffectiveDate:       cmd.EffectiveAt,
		PostingDate:         postingAt,
		Description:         cmd.Description,
		SourceModule:        cmd.EventType,
		ReferenceID:         cmd.EventID,
		TransactionCurrency: cmd.TransactionCurrency,
		ExchangeRate:        cmd.ExchangeRate,
		Lines:               lines,
	}, nil
}

func toID[T ~[16]byte](in *uuid.UUID) *T {
	if in == nil {
		return nil
	}
	val := T(*in)
	return &val
}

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
