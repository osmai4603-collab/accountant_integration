package gateway

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accountant_engine/pkg/sdk"
	"github.com/osmai4603-collab/accountant_engine/storage/memory"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
	"github.com/shopspring/decimal"
)

func TestNewSDKGatewayRequiresEngine(t *testing.T) {
	if _, err := NewSDKGateway(nil, nil, nil); err == nil {
		t.Fatal("expected error when sdk.Engine is nil")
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
