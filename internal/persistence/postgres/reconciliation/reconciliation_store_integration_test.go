package reconciliation

import (
	"context"
	"fmt"
	testutil "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/testutil"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/reconciliation"
	"github.com/shopspring/decimal"
)

func TestReconciliationStoreLoadsAndPersistsUFISPartialPostingEvidence(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	ctx := context.Background()

	const childCount = 5
	parentID := "evt-reconcile-" + uuid.NewString()
	companyID := testutil.InsertUFISParentEvent(t, pool, parentID, "PARTIALLY_POSTED")
	if _, err := pool.Exec(ctx, `UPDATE inbox_events SET ledger_id='ledger-p5' WHERE event_id=$1`, parentID); err != nil {
		t.Fatal(err)
	}
	releaseID := testutil.InsertUFISKnowledgeRelease(t, pool)
	testutil.InsertUFISDecision(t, pool, parentID, releaseID, "", "MULTIPLE_DERIVATIONS", childCount)

	postingSetID := uuid.NewString()
	if _, err := pool.Exec(ctx, `
		INSERT INTO posting_sets (id,parent_event_id,policy,status)
		VALUES ($1,$2,'INDEPENDENT','PARTIALLY_POSTED')`, postingSetID, parentID); err != nil {
		t.Fatal(err)
	}
	semanticKeys := make([]string, childCount)
	entryIDs := make([]string, childCount)
	for i := 0; i < childCount; i++ {
		key := fmt.Sprintf("semantic-sub-key-%d", i)
		semanticKeys[i] = key
		decisionID := testutil.InsertUFISDecision(t, pool, parentID, releaseID, key, "SINGLE_DERIVATION", 1)
		childID := testutil.InsertDerivedEvent(t, pool, parentID, companyID, releaseID, decisionID, key, i)
		status := "PENDING"
		entryID := ""
		if i < 3 {
			status = "POSTED"
			entryID = uuid.NewString()
			entryIDs[i] = entryID
		}
		commandPayload := fmt.Sprintf(`{"Lines":[
			{"AccountID":"%s","TransactionAmount":115.00,"TransactionCurrency":"SAR","FunctionalDebit":115.00,"FunctionalCredit":0},
			{"AccountID":"%s","TransactionAmount":115.00,"TransactionCurrency":"SAR","FunctionalDebit":0,"FunctionalCredit":115.00}
		]}`, uuid.NewString(), uuid.NewString())
		if _, err := pool.Exec(ctx, `
			UPDATE derived_financial_events
			SET posting_set_id=$2,posting_policy='INDEPENDENT',derived_status=$3
			WHERE derived_event_id=$1`, childID, postingSetID, status); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO posting_set_members (
				posting_set_id,derived_event_id,command_key,command_payload,mapping_id,
				mapping_version,rule_id,rule_version,knowledge_release_id,engine_entry_id,status
			) VALUES ($1,$2,$3,$4::jsonb,'mapping-1','map-v1','rule-1','1',$5,$6,$7)`,
			postingSetID, childID, key, commandPayload, releaseID, entryID, status); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO engine_submissions (
			id,event_id,idempotency_key,engine_entry_id,status,amount,currency,response_summary
		) VALUES ($1,$2,$3,$4,'POSTED',115.00,'SAR','{}'::jsonb)`,
		uuid.NewString(), parentID, semanticKeys[0], entryIDs[0]); err != nil {
		t.Fatal(err)
	}

	store, err := NewReconciliationStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now().UTC().Add(-time.Hour)
	request := reconciliation.RunRequest{
		RunID: uuid.New(), TenantID: "tenant-p5", CompanyID: uuid.MustParse(companyID),
		SourceSystem: "pos", LedgerID: "ledger-p5", PeriodStart: start,
		PeriodEnd: start.Add(2 * time.Hour), Currency: "SAR",
		Source: []reconciliation.SourceRecord{{
			SourceRef: parentID, Amount: decimal.NewFromInt(100), Currency: "SAR", OccurredAt: time.Now().UTC(),
		}},
	}
	records, err := store.LoadIntegrationRecords(ctx, request)
	if err != nil {
		t.Fatalf("LoadIntegrationRecords() error = %v", err)
	}
	if len(records) != 1 || !records[0].HasUFISEvidence || len(records[0].DerivedEvents) != childCount {
		t.Fatalf("loaded records = %#v", records)
	}
	for i, child := range records[0].DerivedEvents {
		if child.SubIdempotencyKey != semanticKeys[i] {
			t.Errorf("derived child %d matched key %q, want %q", i, child.SubIdempotencyKey, semanticKeys[i])
		}
		if i < 3 && (child.PostingStatus != "POSTED" || child.EngineEntryID != entryIDs[i]) {
			t.Errorf("posted child %d evidence = %#v", i, child)
		}
		if i == 0 && (!child.EngineAmountPresent || !child.EngineAmount.Equal(decimal.NewFromInt(115)) || child.EngineCurrency != "SAR") {
			t.Errorf("engine submission evidence not matched by semantic key: %#v", child)
		}
		if i == 0 && len(child.PostingLines) != 2 {
			t.Errorf("posting lines = %#v, want 2", child.PostingLines)
		}
	}

	run := reconciliation.Reconcile(request, records, time.Now().UTC())
	if len(run.Discrepancies) != 1 || run.Discrepancies[0].Type != reconciliation.DiscrepancyPartialNEventMismatch {
		t.Fatalf("partial run discrepancies = %#v", run.Discrepancies)
	}
	if run.Discrepancies[0].PostingDisposition != "EXPECTED_PARTIAL" {
		t.Fatalf("partial disposition = %q, want EXPECTED_PARTIAL", run.Discrepancies[0].PostingDisposition)
	}
	if err := store.SaveRun(ctx, run); err != nil {
		t.Fatalf("SaveRun() error = %v", err)
	}
	var persistedType, persistedRelease, persistedRuleVersion, persistedMappingVersion, persistedPolicy, persistedDisposition string
	var expected, posted int
	if err := pool.QueryRow(ctx, `
		SELECT discrepancy_type,knowledge_release_id::text,rule_version,mapping_version,
		       expected_child_count,posted_child_count,posting_policy,posting_disposition
		FROM reconciliation_items WHERE run_id=$1`, run.ID).Scan(
		&persistedType, &persistedRelease, &persistedRuleVersion, &persistedMappingVersion,
		&expected, &posted, &persistedPolicy, &persistedDisposition); err != nil {
		t.Fatal(err)
	}
	if persistedType != string(reconciliation.DiscrepancyPartialNEventMismatch) ||
		persistedRelease != releaseID || persistedRuleVersion != "1" || persistedMappingVersion != "map-v1" ||
		expected != childCount || posted != 3 || persistedPolicy != "INDEPENDENT" ||
		persistedDisposition != "EXPECTED_PARTIAL" {
		t.Fatalf("persisted reconciliation evidence = %q/%q/%q/%q/%d/%d/%q/%q",
			persistedType, persistedRelease, persistedRuleVersion, persistedMappingVersion,
			expected, posted, persistedPolicy, persistedDisposition)
	}
}

func TestReconciliationStoreLoadsEvidenceBackedNoImpact(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	ctx := context.Background()
	parentID := "evt-reconcile-zero-" + uuid.NewString()
	companyID := testutil.InsertUFISParentEvent(t, pool, parentID, "PROCESSING")
	if _, err := pool.Exec(ctx, `UPDATE inbox_events SET ledger_id='ledger-p5' WHERE event_id=$1`, parentID); err != nil {
		t.Fatal(err)
	}
	releaseID := testutil.InsertUFISKnowledgeRelease(t, pool)
	testutil.InsertUFISDecision(t, pool, parentID, releaseID, "", "NO_FINANCIAL_IMPACT", 0)
	if _, err := pool.Exec(ctx, `UPDATE inbox_events SET status='NO_FINANCIAL_IMPACT' WHERE event_id=$1`, parentID); err != nil {
		t.Fatal(err)
	}
	store, err := NewReconciliationStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	request := reconciliation.RunRequest{
		TenantID: "tenant-p5", CompanyID: uuid.MustParse(companyID), SourceSystem: "pos",
		LedgerID: "ledger-p5", PeriodStart: now.Add(-time.Hour), PeriodEnd: now.Add(time.Hour), Currency: "SAR",
		Source: []reconciliation.SourceRecord{{SourceRef: parentID, Amount: decimal.Zero, Currency: "SAR", OccurredAt: now}},
	}
	records, err := store.LoadIntegrationRecords(ctx, request)
	if err != nil || len(records) != 1 {
		t.Fatalf("LoadIntegrationRecords() records=%#v err=%v", records, err)
	}
	run := reconciliation.Reconcile(request, records, now)
	if len(run.Discrepancies) != 0 {
		t.Fatalf("valid NO_FINANCIAL_IMPACT decision produced discrepancies: %#v", run.Discrepancies)
	}
}
