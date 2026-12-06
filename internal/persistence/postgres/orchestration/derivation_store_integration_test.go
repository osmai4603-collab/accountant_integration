package orchestration

import (
	"context"
	"errors"
	testutil "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/testutil"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/derivation"
	"github.com/shopspring/decimal"
)

func storeDerivationParent(parentID, companyID string, at time.Time) contracts.EconomicEvent {
	return contracts.EconomicEvent{
		Envelope: contracts.EventEnvelope{
			EventID:        parentID,
			EventType:      "commerce.sale.completed",
			SchemaVersion:  "1.0",
			TenantID:       "tenant-p5",
			CompanyID:      companyID,
			LedgerID:       "ledger-p5",
			SourceSystem:   "pos",
			SourceEventID:  parentID,
			CorrelationID:  uuid.NewString(),
			IdempotencyKey: parentID,
			OccurredAt:     at,
			EffectiveAt:    at,
			ReceivedAt:     at,
		},
		Currency: "SAR",
	}
}

func storeDerivationInput(releaseID string, at time.Time, derivatives ...derivation.DerivativeSpec) derivation.DerivationInput {
	return derivation.DerivationInput{
		Rule: derivation.RuleRef{ID: "REV-SALE-001", Version: "1", ReasonCode: "SALE_RECOGNIZED"},
		KnowledgeRelease: derivation.KnowledgeRelease{
			ID:                       releaseID,
			EventDictionaryVersion:   "ed-1",
			DataDictionaryVersion:    "dd-1",
			FinancialRulesVersion:    "fr-1",
			AccountingMappingVersion: "am-1",
			ContractSchemaVersion:    "cs-1",
		},
		DecidedAt:   at,
		Derivatives: derivatives,
	}
}

func storeDerivationMoney(t *testing.T, amount string) contracts.Money {
	t.Helper()
	value, err := decimal.NewFromString(amount)
	if err != nil {
		t.Fatal(err)
	}
	money, err := contracts.NewMoney(value, "SAR")
	if err != nil {
		t.Fatal(err)
	}
	return money
}

func TestDerivationStorePersistsMultipleAndReplaysIdempotently(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	store, err := NewDerivationStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	at := time.Date(2026, 3, 1, 9, 30, 0, 0, time.UTC)
	parentID := "evt-derivation-" + uuid.NewString()
	companyID := testutil.InsertUFISParentEvent(t, pool, parentID, "PROCESSING")
	releaseID := testutil.InsertUFISKnowledgeRelease(t, pool)

	parent := storeDerivationParent(parentID, companyID, at)
	input := storeDerivationInput(releaseID, at,
		derivation.DerivativeSpec{
			FinancialEventCode:    "SALE_REVENUE",
			SourceLineKey:         "line-1",
			SemanticTargetKey:     "REVENUE",
			BusinessDiscriminator: "NET",
			Amount:                storeDerivationMoney(t, "100.00"),
		},
		derivation.DerivativeSpec{
			FinancialEventCode:    "SALE_TAX_PAYABLE",
			SourceLineKey:         "line-1",
			SemanticTargetKey:     "TAX",
			BusinessDiscriminator: "VAT",
			Amount:                storeDerivationMoney(t, "15.00"),
		},
	)
	result, err := derivation.NewService().Derive(ctx, parent, input)
	if err != nil {
		t.Fatalf("Derive() error = %v", err)
	}
	if err := store.Save(ctx, result); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	var decisionCount, eventCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM derivation_decisions WHERE parent_event_id=$1`, parentID).Scan(&decisionCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM derived_financial_events WHERE parent_event_id=$1`, parentID).Scan(&eventCount); err != nil {
		t.Fatal(err)
	}
	if decisionCount != len(result.AllDecisions()) || eventCount != len(result.Events) {
		t.Fatalf("persisted decisions=%d events=%d, want %d/%d",
			decisionCount, eventCount, len(result.AllDecisions()), len(result.Events))
	}
	var linked bool
	if err := pool.QueryRow(ctx, `
		SELECT NOT EXISTS (
			SELECT 1 FROM derived_financial_events e
			LEFT JOIN derivation_decisions d ON d.id=e.derivation_decision_id
			WHERE e.parent_event_id=$1
			  AND (d.id IS NULL OR d.sub_idempotency_key <> e.sub_idempotency_key)
		)`, parentID).Scan(&linked); err != nil {
		t.Fatal(err)
	}
	if !linked {
		t.Fatal("derived event and decision identities are not linked")
	}

	// An identical replay is a successful no-op.
	if err := store.Save(ctx, result); err != nil {
		t.Fatalf("identical replay Save() error = %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM derivation_decisions WHERE parent_event_id=$1`, parentID).Scan(&decisionCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM derived_financial_events WHERE parent_event_id=$1`, parentID).Scan(&eventCount); err != nil {
		t.Fatal(err)
	}
	if decisionCount != len(result.AllDecisions()) || eventCount != len(result.Events) {
		t.Fatalf("replay duplicated rows: decisions=%d events=%d", decisionCount, eventCount)
	}

	// Posting/mapping updates are mutable lifecycle state; replay must not reset them.
	if _, err := pool.Exec(ctx, `
		UPDATE derived_financial_events
		SET derived_status='POSTED', mapping_id='mapping-1', mapping_version='1'
		WHERE parent_event_id=$1`, parentID); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, result); err != nil {
		t.Fatalf("replay after lifecycle update error = %v", err)
	}
	var stillPosted int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM derived_financial_events
		WHERE parent_event_id=$1 AND derived_status='POSTED'
		  AND mapping_id='mapping-1' AND mapping_version='1'`, parentID).Scan(&stillPosted); err != nil {
		t.Fatal(err)
	}
	if stillPosted != len(result.Events) {
		t.Fatalf("replay reset lifecycle fields: posted=%d, want %d", stillPosted, len(result.Events))
	}
	rehydrated, found, err := store.Load(ctx, parentID)
	if err != nil || !found || len(rehydrated.Events) != len(result.Events) || len(rehydrated.SupportingDecisions) != len(result.SupportingDecisions) {
		t.Fatalf("Load() found=%v result=%#v err=%v", found, rehydrated, err)
	}
	for _, event := range rehydrated.Events {
		if event.Status != contracts.DerivedStatusPosted {
			t.Fatalf("rehydrated child %s status = %s, want POSTED", event.DerivedEventID, event.Status)
		}
	}

	// Different immutable evidence for the same semantic identity fails closed.
	tampered := result
	tampered.Events = append([]contracts.DerivedFinancialEvent(nil), result.Events...)
	tampered.Events[0].Amount = storeDerivationMoney(t, "999.00")
	if err := store.Save(ctx, tampered); !errors.Is(err, ErrDerivationReplayConflict) {
		t.Fatalf("conflicting replay error = %v, want ErrDerivationReplayConflict", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM derived_financial_events WHERE parent_event_id=$1`, parentID).Scan(&eventCount); err != nil {
		t.Fatal(err)
	}
	if eventCount != len(result.Events) {
		t.Fatalf("conflicting replay changed event count to %d", eventCount)
	}
}

func TestDerivationStorePersistsNoImpactDecisionForParentStatus(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	store, err := NewDerivationStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	at := time.Date(2026, 3, 1, 9, 30, 0, 0, time.UTC)
	parentID := "evt-no-impact-" + uuid.NewString()
	companyID := testutil.InsertUFISParentEvent(t, pool, parentID, "PROCESSING")
	releaseID := testutil.InsertUFISKnowledgeRelease(t, pool)

	input := storeDerivationInput(releaseID, at)
	input.Rule.ReasonCode = "INVOICE_NOT_RECOGNIZED"
	result, err := derivation.NewService().Derive(ctx, storeDerivationParent(parentID, companyID, at), input)
	if err != nil {
		t.Fatalf("Derive() error = %v", err)
	}
	if err := store.Save(ctx, result); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE inbox_events SET status='NO_FINANCIAL_IMPACT' WHERE event_id=$1`, parentID); err != nil {
		t.Fatalf("parent transition with persisted evidence failed: %v", err)
	}
	var count int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM derivation_decisions
		WHERE parent_event_id=$1 AND outcome='NO_FINANCIAL_IMPACT'
		  AND reason_code='INVOICE_NOT_RECOGNIZED'`, parentID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("no-impact decision count = %d, want 1", count)
	}
}
