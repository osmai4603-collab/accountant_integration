package gateway

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accounting_engine/pkg/sdk"
	"github.com/osmai4603-collab/accounting_engine/storage/memory"
	"github.com/shopspring/decimal"
)

func TestNewSDKGatewayRequiresEngine(t *testing.T) {
	if _, err := NewSDKGateway(nil, nil, nil); err == nil {
		t.Fatal("expected error when sdk.Engine is nil")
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

	res, err := gw.Submit(context.Background(), EngineCommand{
		EventID:        "evt_1",
		EventType:      "commerce.sale.completed",
		ActorID:        "system",
		CompanyID:      uuid.New(),
		IdempotencyKey: "", // missing on purpose
		EffectiveAt:    time.Now().UTC(),
		Lines: []DraftLine{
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
	if res.Status != StatusEngineRejected {
		t.Fatalf("expected StatusEngineRejected, got %s", res.Status)
	}
}
