package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/rules"
)

func TestRulesStoreLoadsReleaseAndSelectsMostSpecificEffectiveRule(t *testing.T) {
	pool := newIsolatedIntegrationDB(t)
	store, err := NewRulesStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	companyID := uuid.New()
	releaseID := insertUfisKnowledgeRelease(t, pool)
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
	pool := newIsolatedIntegrationDB(t)
	store, err := NewRulesStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	parentID := "evt-rule-decision-" + uuid.NewString()
	insertUfisParentEvent(t, pool, parentID, "PROCESSING")
	releaseID := insertUfisKnowledgeRelease(t, pool)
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
