package gateway

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	publicevents "github.com/osmai4603-collab/accountant_engine/pkg/spi/events"
	"github.com/osmai4603-collab/accountant_engine/storage/memory"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
	"github.com/shopspring/decimal"
)

func TestOpenEngineStatusSourceRequiresDSN(t *testing.T) {
	if _, err := OpenEngineStatusSource(context.Background(), "   "); err == nil {
		t.Fatal("expected error when engine DSN is empty")
	}
}

func TestEngineStatusSourceNilReceiverIsSafe(t *testing.T) {
	var source *EngineStatusSource
	if source.StatusReader() != nil {
		t.Fatal("nil source should not expose a status reader")
	}
	if err := source.Ping(context.Background()); err == nil {
		t.Fatal("nil source Ping should return an error")
	}
	source.Close()
}

func TestStatusReaderReflectsEngineIdempotencyState(t *testing.T) {
	ctx := context.Background()
	adapter := memory.New()
	companyID := uuid.New()
	sourceSystem := "commerce"
	idempotencyKey := "idem-status-1"

	reader, err := NewStatusReader(adapter.Ports().Events.Idempotency)
	if err != nil {
		t.Fatalf("NewStatusReader: %v", err)
	}

	if _, err := reader.GetStatus(ctx, companyID, sourceSystem, idempotencyKey); !errors.Is(err, port.ErrStatusNotFound) {
		t.Fatalf("unknown idempotency key error = %v; want port.ErrStatusNotFound", err)
	}

	record := publicevents.Ingestion{
		CompanyID:      companyID,
		SourceSystem:   sourceSystem,
		IdempotencyKey: idempotencyKey,
		EventType:      "commerce.sale.completed",
		PayloadHash:    "hash",
	}
	if _, claimed, err := adapter.Ports().Events.Idempotency.ClaimPublicEventIngestion(ctx, record); err != nil || !claimed {
		t.Fatalf("claim ingestion = claimed:%v err:%v", claimed, err)
	}
	result, err := reader.GetStatus(ctx, companyID, sourceSystem, idempotencyKey)
	if err != nil {
		t.Fatalf("GetStatus while started: %v", err)
	}
	if result.Status != port.StatusInProgress {
		t.Fatalf("started status = %s; want %s", result.Status, port.StatusInProgress)
	}

	amount, err := types.NewMoney(decimal.NewFromInt(50), "SAR")
	if err != nil {
		t.Fatal(err)
	}
	zero, err := types.Zero("SAR")
	if err != nil {
		t.Fatal(err)
	}
	entry := journal.JournalEntry{
		ID:                  types.JournalEntryID(uuid.New()),
		EntryNumber:         "JE-STATUS-1",
		TransactionCurrency: "SAR",
		Lines: []journal.EntryLine{
			{TransactionAmount: amount, TransactionCurrency: "SAR", FunctionalDebit: amount, FunctionalCredit: zero},
			{TransactionAmount: amount, TransactionCurrency: "SAR", FunctionalDebit: zero, FunctionalCredit: amount},
		},
	}
	scoped, ok := adapter.Ports().Events.Idempotency.(publicevents.ScopedIdempotencyStore)
	if !ok {
		t.Fatal("memory idempotency store does not implement ScopedIdempotencyStore")
	}
	if err := scoped.CompletePublicEventIngestionForSource(ctx, companyID, sourceSystem, idempotencyKey, "hash", entry); err != nil {
		t.Fatalf("complete ingestion: %v", err)
	}
	result, err = reader.GetStatus(ctx, companyID, sourceSystem, idempotencyKey)
	if err != nil {
		t.Fatalf("GetStatus after completion: %v", err)
	}
	if result.Status != port.StatusPosted || result.EntryID != uuid.UUID(entry.ID).String() ||
		result.EntryNumber != "JE-STATUS-1" || !result.Amount.Equal(decimal.NewFromInt(50)) || result.Currency != "SAR" {
		t.Fatalf("posted status = %+v; want POSTED JE-STATUS-1 50 SAR", result)
	}
}
