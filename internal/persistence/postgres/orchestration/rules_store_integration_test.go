package orchestration

import (
	"context"
	testutil "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/testutil"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/rules"
	"github.com/shopspring/decimal"
)

func TestRulesStoreLoadsReleaseAndSelectsMostSpecificEffectiveRule(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	store, err := NewRulesStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	companyID := uuid.New()
	releaseID := testutil.InsertUFISKnowledgeRelease(t, pool)
	effectiveFrom := time.Now().UTC().Add(-time.Minute)
	eventCode := "SALE_REVENUE"
	insert := func(scope rules.ScopeType, tenant string, company uuid.UUID, ruleID string) {
		t.Helper()
		var tenantValue, companyValue any
		if tenant != "" {
			tenantValue = tenant
		}
		if company != uuid.Nil {
			companyValue = company
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO ufis_financial_rules (
				id, rule_id, version, name_ar, description, event_code, eligibility_predicate,
				recognition_basis, measurement_basis, reason_code, outcome, reversal_policy,
				scope_type, tenant_id, company_id, knowledge_release_id, effective_from, created_by
			) VALUES ($1,$2,'1',$2,'test rule',$3,'{}'::jsonb,'IFRS_15','TRANSACTION_AMOUNT',
				$2,'SINGLE_DERIVATION','NONE',$4,$5,$6,$7,$8,'test')`,
			uuid.New(), ruleID, eventCode, string(scope), tenantValue, companyValue, uuid.MustParse(releaseID), effectiveFrom); err != nil {
			t.Fatalf("insert %s rule: %v", scope, err)
		}
	}
	insert(rules.ScopeGlobal, "", uuid.Nil, "global-sale")
	insert(rules.ScopeTenant, "tenant-a", uuid.Nil, "tenant-sale")
	insert(rules.ScopeCompany, "tenant-a", companyID, "company-sale")

	selected, err := store.EffectiveRule(ctx, rules.Scope{TenantID: "tenant-a", CompanyID: companyID}, eventCode, effectiveFrom.Add(time.Hour))
	if err != nil || selected.RuleID != "company-sale" {
		t.Fatalf("company rule = %q, %v; want company-sale", selected.RuleID, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE ufis_financial_rules SET is_active=FALSE WHERE rule_id='company-sale'`); err != nil {
		t.Fatal(err)
	}
	pinned, err := store.PinnedRule(ctx, rules.Scope{TenantID: "tenant-a", CompanyID: companyID}, eventCode, "company-sale", "1", effectiveFrom.Add(time.Hour))
	if err != nil || pinned.RuleID != "company-sale" || pinned.IsActive {
		t.Fatalf("pinned historical rule = %#v, %v", pinned, err)
	}
	selected, err = store.EffectiveRule(ctx, rules.Scope{TenantID: "tenant-a", CompanyID: uuid.New()}, eventCode, effectiveFrom.Add(time.Hour))
	if err != nil || selected.RuleID != "tenant-sale" {
		t.Fatalf("tenant fallback = %q, %v; want tenant-sale", selected.RuleID, err)
	}
	selected, err = store.EffectiveRule(ctx, rules.Scope{TenantID: "tenant-b", CompanyID: uuid.New()}, eventCode, effectiveFrom.Add(time.Hour))
	if err != nil || selected.RuleID != "global-sale" {
		t.Fatalf("global fallback = %q, %v; want global-sale", selected.RuleID, err)
	}

	release, err := store.KnowledgeRelease(ctx, uuid.MustParse(releaseID))
	if err != nil {
		t.Fatalf("KnowledgeRelease() error = %v", err)
	}
	if release.ID.String() != releaseID || release.DataDictionaryVersion != "dd-1" || release.AccountingMappingVersion != "am-1" {
		t.Fatalf("loaded release = %#v", release)
	}
}

func TestRulesStoreSavesNoImpactDecisionAppendOnly(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	store, err := NewRulesStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	parentID := "evt-rule-decision-" + uuid.NewString()
	testutil.InsertUFISParentEvent(t, pool, parentID, "PROCESSING")
	releaseID := testutil.InsertUFISKnowledgeRelease(t, pool)
	decision := contracts.DerivationDecision{
		ID: uuid.NewString(), ParentEventID: parentID, ParentIdempotencyKey: parentID,
		Outcome: contracts.DerivationOutcomeNoImpact, DerivedCount: 0,
		RuleID: "NO-SALE-001", RuleVersion: "1", ReasonCode: "NO_RECOGNIZABLE_AMOUNT",
		KnowledgeReleaseID: releaseID, EventDictionaryVersion: "ed-1", DataDictionaryVersion: "dd-1",
		ContractSchemaVersion: "cs-1", DecidedAt: time.Now().UTC(),
	}
	if err := store.SaveDecision(ctx, decision); err != nil {
		t.Fatalf("SaveDecision() error = %v", err)
	}
	if err := store.SaveDecision(ctx, decision); err != nil {
		t.Fatalf("identical replay error = %v", err)
	}
	changed := decision
	changed.ReasonCode = "CHANGED_REASON"
	if err := store.SaveDecision(ctx, changed); err == nil {
		t.Fatal("conflicting decision replay must fail closed")
	}
}

func TestRulesStorePersistsAndReplaysEachChildEvaluation(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	ctx := context.Background()
	parentID := "evt-rule-evaluations-" + uuid.NewString()
	companyID := testutil.InsertUFISParentEvent(t, pool, parentID, "PROCESSING")
	releaseID := testutil.InsertUFISKnowledgeRelease(t, pool)
	decisionID := testutil.InsertUFISDecision(t, pool, parentID, releaseID, "child-key", "SINGLE_DERIVATION", 1)
	childID := testutil.InsertDerivedEvent(t, pool, parentID, companyID, releaseID, decisionID, "child-key", 0)
	store, err := NewRulesStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	amount, err := contracts.NewMoney(decimal.NewFromInt(115), "SAR")
	if err != nil {
		t.Fatal(err)
	}
	evaluation := contracts.RuleEvaluation{ID: uuid.NewString(), DerivedEventID: childID, Outcome: "ELIGIBLE",
		ReasonCode: "RULE_ELIGIBLE", RuleID: "rule-1", RuleVersion: "1", KnowledgeReleaseID: releaseID,
		EventDictionaryVersion: "ed-1", DataDictionaryVersion: "dd-1", FinancialRulesVersion: "fr-1",
		AccountingMappingVersion: "am-1", ContractSchemaVersion: "cs-1", MeasuredAmount: amount,
		EvaluatedAt: time.Now().UTC()}
	if err := store.SaveEvaluationAndStatus(ctx, evaluation); err != nil {
		t.Fatalf("SaveEvaluationAndStatus() error = %v", err)
	}
	loaded, err := store.LoadEvaluations(ctx, parentID)
	if err != nil || len(loaded) != 1 || !loaded[childID].MeasuredAmount.Equals(amount) {
		t.Fatalf("LoadEvaluations() = %#v, %v", loaded, err)
	}
	var childStatus string
	if err := pool.QueryRow(ctx, `SELECT derived_status FROM derived_financial_events WHERE derived_event_id=$1`, uuid.MustParse(childID)).Scan(&childStatus); err != nil {
		t.Fatal(err)
	}
	if childStatus != "PENDING" {
		t.Fatalf("eligible child status = %s, want PENDING", childStatus)
	}
	changed := evaluation
	changed.MeasuredAmount, _ = contracts.NewMoney(decimal.NewFromInt(114), "SAR")
	if err := store.SaveEvaluationAndStatus(ctx, changed); err == nil {
		t.Fatal("changed measured amount on replay must conflict")
	}
	if _, err := pool.Exec(ctx, `UPDATE derived_rule_evaluations SET reason_code='MUTATED' WHERE derived_event_id=$1`, uuid.MustParse(childID)); err == nil {
		t.Fatal("direct mutation of saved rule evidence must be rejected")
	}
}

func TestNoFinancialImpactAcceptsOnlyWhenEveryDerivedChildIsNotApplicable(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	ctx := context.Background()
	parentID := "evt-all-not-applicable-" + uuid.NewString()
	companyID := testutil.InsertUFISParentEvent(t, pool, parentID, "PROCESSING")
	releaseID := testutil.InsertUFISKnowledgeRelease(t, pool)
	testutil.InsertUFISDecision(t, pool, parentID, releaseID, "", "MULTIPLE_DERIVATIONS", 2)
	childIDs := []string{
		testutil.InsertDerivedEvent(t, pool, parentID, companyID, releaseID, testutil.InsertUFISDecision(t, pool, parentID, releaseID, "child-a", "MULTIPLE_DERIVATIONS", 2), "child-a", 0),
		testutil.InsertDerivedEvent(t, pool, parentID, companyID, releaseID, testutil.InsertUFISDecision(t, pool, parentID, releaseID, "child-b", "MULTIPLE_DERIVATIONS", 2), "child-b", 1),
	}
	store, err := NewRulesStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	for _, childID := range childIDs {
		evaluation := contracts.RuleEvaluation{ID: uuid.NewString(), DerivedEventID: childID, Outcome: "NOT_APPLICABLE",
			ReasonCode: "NO_FINANCIAL_IMPACT", RuleID: "rule-1", RuleVersion: "1", KnowledgeReleaseID: releaseID,
			EventDictionaryVersion: "ed-1", DataDictionaryVersion: "dd-1", FinancialRulesVersion: "fr-1",
			AccountingMappingVersion: "am-1", ContractSchemaVersion: "cs-1", EvaluatedAt: time.Now().UTC()}
		if err := store.SaveEvaluationAndStatus(ctx, evaluation); err != nil {
			t.Fatalf("save NOT_APPLICABLE evidence: %v", err)
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE inbox_events SET status='NO_FINANCIAL_IMPACT' WHERE event_id=$1`, parentID); err != nil {
		t.Fatalf("all-NOT_APPLICABLE parent transition rejected: %v", err)
	}
	var naChildren int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM derived_financial_events WHERE parent_event_id=$1 AND derived_status='NOT_APPLICABLE'`, parentID).Scan(&naChildren); err != nil {
		t.Fatal(err)
	}
	if naChildren != len(childIDs) {
		t.Fatalf("NOT_APPLICABLE children = %d, want %d", naChildren, len(childIDs))
	}
}
