package gateway

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accountant_engine/pkg/sdk"
	publicapplication "github.com/osmai4603-collab/accountant_engine/pkg/spi/application"
	"github.com/osmai4603-collab/accountant_engine/storage/memory"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
	"github.com/shopspring/decimal"
)

type recordingLedger struct {
	reverseCtx context.Context
	getCtxs    []context.Context
	reversed   journal.JournalEntry
	reverseErr error
	getErr     error
}

func (*recordingLedger) PostEntry(context.Context, journal.JournalEntry) (journal.JournalEntry, error) {
	return journal.JournalEntry{}, errors.New("PostEntry is not used")
}
func (l *recordingLedger) ReverseEntry(ctx context.Context, _ types.CompanyID, _ types.JournalEntryID, _ string) (journal.JournalEntry, error) {
	l.reverseCtx = ctx
	return l.reversed, l.reverseErr
}
func (l *recordingLedger) GetEntry(ctx context.Context, _ types.CompanyID, _ types.JournalEntryID) (journal.JournalEntry, error) {
	l.getCtxs = append(l.getCtxs, ctx)
	return journal.JournalEntry{}, l.getErr
}

type recordingEngine struct {
	sdk.Engine
	ledger sdk.LedgerService
}

func (e *recordingEngine) Ledger() sdk.LedgerService { return e.ledger }

func TestNewSDKGatewayRequiresEngine(t *testing.T) {
	if _, err := NewSDKGateway(nil, nil, nil); err == nil {
		t.Fatal("expected error when sdk.Engine is nil")
	}
}

func TestSDKGatewayReverseEntryAttachesPrincipal(t *testing.T) {
	companyID := uuid.New()
	entryID := uuid.New()
	reversedID := uuid.New()
	ledger := &recordingLedger{
		reversed: journal.JournalEntry{ID: types.JournalEntryID(reversedID)},
	}
	gw, err := NewSDKGateway(&recordingEngine{ledger: ledger}, nil, nil)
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
		t.Fatal("ReverseEntry did not attach Principal to ReverseEntry context")
	}
	if principal.ActorID != "worker-1" || principal.TenantID != "tenant-a" ||
		len(principal.CompanyIDs) != 1 || principal.CompanyIDs[0] != types.CompanyID(companyID) {
		t.Fatalf("ReverseEntry principal = %+v", principal)
	}
}

func TestSDKGatewayReverseEntryRejectsMissingIdentity(t *testing.T) {
	ledger := &recordingLedger{}
	gw, err := NewSDKGateway(&recordingEngine{ledger: ledger}, nil, nil)
	if err != nil {
		t.Fatalf("NewSDKGateway: %v", err)
	}
	result, err := gw.ReverseEntry(context.Background(), port.ReverseCommand{
		CompanyID: uuid.New(),
		EntryID:   uuid.NewString(),
		Reason:    "compensation",
		ActorID:   "",
		TenantID:  "tenant-a",
	})
	if err == nil || result.Status != port.StatusEngineRejected || result.FailureClass != "validation" {
		t.Fatalf("invalid reversal = %+v err = %v", result, err)
	}
	if ledger.reverseCtx != nil {
		t.Fatal("invalid reversal reached the engine")
	}
}

func TestBuildJournalDraftUsesStableIDsForIdempotentRetries(t *testing.T) {
	companyID := uuid.New()
	command := port.EngineCommand{
		EventID: "event-stable-1", EventType: "commerce.sale.completed", ActorID: "worker",
		TenantID: "tenant", CompanyID: companyID, LedgerID: "primary", JournalID: uuid.New(),
		SourceSystem: "pos", IdempotencyKey: "sale-stable-1", EffectiveAt: time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC),
		TransactionCurrency: "SAR", ExchangeRate: decimal.NewFromInt(1),
		Lines: []port.DraftLine{
			{AccountID: uuid.New(), TransactionAmount: decimal.NewFromInt(100), TransactionCurrency: "SAR", ExchangeRate: decimal.NewFromInt(1), FunctionalDebit: decimal.NewFromInt(100)},
			{AccountID: uuid.New(), TransactionAmount: decimal.NewFromInt(100), TransactionCurrency: "SAR", ExchangeRate: decimal.NewFromInt(1), FunctionalCredit: decimal.NewFromInt(100)},
		},
	}
	first, err := buildJournalDraft(command, types.CompanyID(companyID))
	if err != nil {
		t.Fatal(err)
	}
	second, err := buildJournalDraft(command, types.CompanyID(companyID))
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID {
		t.Fatalf("journal entry IDs differ across retries: %s and %s", first.ID, second.ID)
	}
	if len(first.Lines) != len(second.Lines) {
		t.Fatalf("journal line count changed across retries: %d and %d", len(first.Lines), len(second.Lines))
	}
	for i := range first.Lines {
		if first.Lines[i].ID != second.Lines[i].ID {
			t.Errorf("journal line %d IDs differ across retries: %s and %s", i, first.Lines[i].ID, second.Lines[i].ID)
		}
	}
}

func TestEntryTotalsReadConfirmedTransactionAmountFromPostedLines(t *testing.T) {
	amount, err := types.NewMoney(decimal.RequireFromString("12.50"), "SAR")
	if err != nil {
		t.Fatal(err)
	}
	zero, err := types.Zero("SAR")
	if err != nil {
		t.Fatal(err)
	}
	entry := journal.JournalEntry{TransactionCurrency: "SAR", Lines: []journal.EntryLine{
		{TransactionAmount: amount, TransactionCurrency: "SAR", FunctionalDebit: amount, FunctionalCredit: zero},
		{TransactionAmount: amount, TransactionCurrency: "SAR", FunctionalDebit: zero, FunctionalCredit: amount},
	}}
	gotAmount, gotCurrency := entryTotals(entry)
	if !gotAmount.Equal(decimal.RequireFromString("12.50")) || gotCurrency != "SAR" {
		t.Fatalf("posted entry totals = %s %s; want 12.50 SAR", gotAmount, gotCurrency)
	}
}

func TestSDKGatewayValidateCommandRejectsMissingFields(t *testing.T) {
	adapter := memory.New()
	engine, err := sdk.NewBuilder(sdk.WithStoragePorts(adapter.Ports())).Build(context.Background())
	if err != nil {
		t.Fatalf("build memory engine: %v", err)
	}
	defer func() { _ = engine.Close() }()

	gw, err := NewSDKGateway(engine, adapter.Ports().Events.Idempotency, nil)
	if err != nil {
		t.Fatalf("NewSDKGateway: %v", err)
	}

	res, err := gw.Submit(context.Background(), port.EngineCommand{
		EventID:        "evt_1",
		EventType:      "commerce.sale.completed",
		ActorID:        "system",
		CompanyID:      uuid.New(),
		IdempotencyKey: "", // missing on purpose
		EffectiveAt:    time.Now().UTC(),
		Lines: []port.DraftLine{
			{
				AccountID:        uuid.New(),
				FunctionalDebit:  decimal.NewFromInt(100),
				FunctionalCredit: decimal.Zero,
			},
		},
	})
	if err == nil {
		t.Fatal("expected validation error for empty idempotency_key")
	}
	if res.Status != port.StatusEngineRejected {
		t.Fatalf("expected port.StatusEngineRejected, got %s", res.Status)
	}
}
