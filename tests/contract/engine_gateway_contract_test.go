package contract

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	engineevents "github.com/osmai4603-collab/accountant_engine/pkg/api/v1/events"
	enginejournal "github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	enginetypes "github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accountant_engine/pkg/sdk"
	publicapplication "github.com/osmai4603-collab/accountant_engine/pkg/spi/application"
	publicevents "github.com/osmai4603-collab/accountant_engine/pkg/spi/events"
	"github.com/osmai4603-collab/accountant_engine/storage/memory"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/gateway"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
	"github.com/shopspring/decimal"
)

type contractEngine struct {
	sdk.Engine
	events *contractEventService
	ledger *contractLedgerService
}

func (e *contractEngine) Events() sdk.EventIngestionService { return e.events }
func (e *contractEngine) Ledger() sdk.LedgerService         { return e.ledger }

type contractLedgerService struct {
	reverseCtx context.Context
	getCtxs    []context.Context
	result     enginejournal.JournalEntry
	err        error
}

func (*contractLedgerService) PostEntry(context.Context, enginejournal.JournalEntry) (enginejournal.JournalEntry, error) {
	return enginejournal.JournalEntry{}, errors.New("PostEntry is not used by this contract test")
}
func (l *contractLedgerService) ReverseEntry(ctx context.Context, _ enginetypes.CompanyID, _ enginetypes.JournalEntryID, _ string) (enginejournal.JournalEntry, error) {
	l.reverseCtx = ctx
	return l.result, l.err
}
func (l *contractLedgerService) GetEntry(ctx context.Context, _ enginetypes.CompanyID, _ enginetypes.JournalEntryID) (enginejournal.JournalEntry, error) {
	l.getCtxs = append(l.getCtxs, ctx)
	return enginejournal.JournalEntry{}, l.err
}

type contractEventService struct {
	received []engineevents.AccountingEvent
	result   enginejournal.JournalEntry
	err      error
}

func (s *contractEventService) ProcessEvent(_ context.Context, event engineevents.AccountingEvent) (enginejournal.JournalEntry, error) {
	s.received = append(s.received, event)
	return s.result, s.err
}

func (*contractEventService) GetEventStatus(context.Context, sdk.EventStatusQuery) (sdk.EventStatus, error) {
	return sdk.EventStatus{}, errors.New("GetEventStatus is not part of the EngineGateway contract test")
}

type contractHealthChecker struct{ err error }

func (h *contractHealthChecker) Ping(context.Context) error { return h.err }

func TestEngineGatewaySubmitContractTranslatesCommands(t *testing.T) {
	companyID := uuid.New()
	entry := contractJournalEntry(t, uuid.New())
	events := &contractEventService{result: entry}
	health := &contractHealthChecker{}
	gw, err := gateway.NewSDKGateway(&contractEngine{events: events}, health)
	if err != nil {
		t.Fatalf("NewSDKGateway: %v", err)
	}

	effectiveAt := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	command := port.EngineCommand{
		EventID: "event-1", EventType: "commerce.sale.completed", ActorID: "contract",
		TenantID: "tenant-a", CompanyID: companyID, LedgerID: "primary", JournalID: uuid.New(),
		SourceSystem: "pos", CorrelationID: "corr-1", IdempotencyKey: "idem-1",
		EffectiveAt: effectiveAt, TransactionCurrency: "SAR", ExchangeRate: decimal.NewFromInt(1),
		FunctionalCurrency: "SAR",
		Lines: []port.DraftLine{
			{AccountID: uuid.New(), TransactionAmount: decimal.NewFromInt(100), TransactionCurrency: "SAR",
				ExchangeRate: decimal.NewFromInt(1), FunctionalCurrency: "SAR", FunctionalDebit: decimal.NewFromInt(100)},
			{AccountID: uuid.New(), TransactionAmount: decimal.NewFromInt(100), TransactionCurrency: "SAR",
				ExchangeRate: decimal.NewFromInt(1), FunctionalCurrency: "SAR", FunctionalCredit: decimal.NewFromInt(100)},
		},
	}
	result, err := gw.Submit(context.Background(), command)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if result.Status != port.StatusPosted || result.EntryID != uuid.UUID(entry.ID).String() ||
		result.EntryNumber != entry.EntryNumber || !result.Amount.Equal(decimal.NewFromInt(100)) || result.Currency != "SAR" {
		t.Fatalf("Submit result = %+v; want POSTED entry with 100 SAR", result)
	}
	if len(events.received) != 1 {
		t.Fatalf("engine received %d events; want 1", len(events.received))
	}
	submitted := events.received[0]
	if submitted.EventID != command.EventID || submitted.EventType != command.EventType ||
		submitted.CompanyID != enginetypes.CompanyID(companyID) || submitted.LedgerID != command.LedgerID ||
		submitted.SourceSystem != command.SourceSystem || submitted.CorrelationID != command.CorrelationID ||
		submitted.IdempotencyKey != command.IdempotencyKey || !submitted.EffectiveDate.Equal(command.EffectiveAt) {
		t.Fatalf("engine received a translated event that violates the contract: %#v", submitted)
	}
	if submitted.JournalDraft == nil || len(submitted.JournalDraft.Lines) != 2 ||
		submitted.JournalDraft.TransactionCurrency != "SAR" {
		t.Fatalf("engine received an invalid journal draft: %#v", submitted.JournalDraft)
	}
	if err := gw.HealthCheck(context.Background()); err != nil {
		t.Fatalf("HealthCheck before failure: %v", err)
	}
	health.err = errors.New("engine storage unavailable")
	if err := gw.HealthCheck(context.Background()); err == nil {
		t.Fatal("HealthCheck should surface the engine health failure")
	}
}

func TestEngineGatewayReverseContractAttachesPrincipal(t *testing.T) {
	companyID := uuid.New()
	entryID := uuid.New()
	reversedID := uuid.New()
	ledger := &contractLedgerService{
		result: enginejournal.JournalEntry{ID: enginetypes.JournalEntryID(reversedID)},
	}
	gw, err := gateway.NewSDKGateway(&contractEngine{
		events: &contractEventService{},
		ledger: ledger,
	}, nil)
	if err != nil {
		t.Fatalf("NewSDKGateway: %v", err)
	}

	result, err := gw.ReverseEntry(context.Background(), port.ReverseCommand{
		CompanyID: companyID,
		EntryID:   entryID.String(),
		Reason:    "ADQ-07 atomic posting-set compensation",
		ActorID:   "worker-1",
		TenantID:  "tenant-a",
	})
	if err != nil {
		t.Fatalf("ReverseEntry: %v", err)
	}
	if result.Status != port.StatusPosted || result.EntryID != reversedID.String() {
		t.Fatalf("ReverseEntry result = %+v", result)
	}
	principal, ok := publicapplication.PrincipalFromContext(ledger.reverseCtx)
	if !ok {
		t.Fatal("ReverseEntry did not attach Principal to the engine context")
	}
	if principal.ActorID != "worker-1" || principal.TenantID != "tenant-a" ||
		len(principal.CompanyIDs) != 1 || principal.CompanyIDs[0] != enginetypes.CompanyID(companyID) {
		t.Fatalf("ReverseEntry principal = %+v", principal)
	}
}

func TestEngineGatewayRejectsInvalidCommandsBeforeCallingEngine(t *testing.T) {
	events := &contractEventService{result: contractJournalEntry(t, uuid.New())}
	gw, err := gateway.NewSDKGateway(&contractEngine{events: events}, nil)
	if err != nil {
		t.Fatalf("NewSDKGateway: %v", err)
	}
	result, err := gw.Submit(context.Background(), port.EngineCommand{
		EventID: "event-1", EventType: "commerce.sale.completed", ActorID: "contract", CompanyID: uuid.New(),
	})
	if err == nil || result.Status != port.StatusEngineRejected || result.FailureClass != "validation" {
		t.Fatalf("invalid Submit result = %+v err = %v; want ENGINE_REJECTED validation error", result, err)
	}
	if len(events.received) != 0 {
		t.Fatalf("engine received %d events for an invalid command; want 0", len(events.received))
	}
}

func TestEngineGatewayGetStatusContractReflectsIdempotencyStore(t *testing.T) {
	ctx := context.Background()
	companyID := uuid.New()
	const sourceSystem, idempotencyKey = "pos", "idem-status-1"
	adapter := memory.New()
	store := adapter.Ports().Events.Idempotency
	entry := contractJournalEntry(t, uuid.New())
	engine, err := sdk.NewBuilder(sdk.WithStoragePorts(adapter.Ports())).Build(ctx)
	if err != nil {
		t.Fatalf("build memory engine: %v", err)
	}
	defer func() { _ = engine.Close() }()

	gw, err := gateway.NewSDKGateway(engine, nil)
	if err != nil {
		t.Fatalf("NewSDKGateway: %v", err)
	}
	if _, err := gw.GetStatus(ctx, companyID, sourceSystem, idempotencyKey); !errors.Is(err, port.ErrStatusNotFound) {
		t.Fatalf("unknown GetStatus error = %v; want ErrStatusNotFound", err)
	}

	record := publicevents.Ingestion{
		CompanyID: companyID, SourceSystem: sourceSystem, IdempotencyKey: idempotencyKey,
		EventType: "commerce.sale.completed", PayloadHash: "hash",
	}
	if _, claimed, err := store.ClaimPublicEventIngestion(ctx, record); err != nil || !claimed {
		t.Fatalf("claim ingestion = claimed:%v err:%v", claimed, err)
	}
	scoped, ok := store.(publicevents.ScopedIdempotencyStore)
	if !ok {
		t.Fatal("memory idempotency store must expose the scoped status contract")
	}
	if err := scoped.CompletePublicEventIngestionForSource(ctx, companyID, sourceSystem, idempotencyKey, "hash", entry); err != nil {
		t.Fatalf("complete ingestion: %v", err)
	}
	result, err := gw.GetStatus(ctx, companyID, sourceSystem, idempotencyKey)
	if err != nil {
		t.Fatalf("GetStatus: %v", err)
	}
	if result.Status != port.StatusPosted || result.EntryID != uuid.UUID(entry.ID).String() {
		t.Fatalf("GetStatus result = %+v; want POSTED entry %s", result, uuid.UUID(entry.ID))
	}
}

func contractJournalEntry(t *testing.T, entryID uuid.UUID) enginejournal.JournalEntry {
	t.Helper()
	amount, err := enginetypes.NewMoney(decimal.NewFromInt(100), "SAR")
	if err != nil {
		t.Fatal(err)
	}
	zero, err := enginetypes.Zero("SAR")
	if err != nil {
		t.Fatal(err)
	}
	return enginejournal.JournalEntry{
		ID: enginetypes.JournalEntryID(entryID), EntryNumber: "JE-CONTRACT-1",
		TransactionCurrency: "SAR",
		Lines: []enginejournal.EntryLine{
			{TransactionAmount: amount, TransactionCurrency: "SAR", FunctionalDebit: amount, FunctionalCredit: zero},
			{TransactionAmount: amount, TransactionCurrency: "SAR", FunctionalDebit: zero, FunctionalCredit: amount},
		},
	}
}
