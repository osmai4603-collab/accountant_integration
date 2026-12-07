package ufis

import (
	"context"
	"encoding/json"
	"errors"
	testutil "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/testutil"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/osmai4603-collab/accountant_integration/internal/admin"
	"github.com/osmai4603-collab/accountant_integration/internal/identity"
	"github.com/osmai4603-collab/accountant_integration/internal/mapping"
	orchestrationpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/orchestration"
	securitypostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/security"
	"github.com/osmai4603-collab/accountant_integration/internal/rules"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
)

func TestUFISAdminStoreEnforcesVersionLifecycleAndDatabaseImmutability(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	if err := CheckUFISAdminSchema(context.Background(), pool); err != nil {
		t.Fatalf("P7 schema check: %v", err)
	}
	store, err := NewUFISAdminStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	companyID := uuid.New()
	from := time.Now().UTC().Add(-time.Hour).Truncate(time.Microsecond)
	definition := ruleAdminDefinition("sale-rule", "1", companyID, from, nil)
	draft, err := store.CreateDraft(ctx, admin.UFISRule, definition, "creator", "CONFIG_ADMIN", "initial release", nil)
	if err != nil {
		t.Fatalf("create draft: %v", err)
	}
	visible, err := store.ListVersions(ctx, "tenant-p2-test", []uuid.UUID{companyID}, admin.UFISRule)
	if err != nil || len(visible) != 1 || visible[0].ID != draft.ID {
		t.Fatalf("company-scoped list=%#v err=%v", visible, err)
	}
	hidden, err := store.GetVersion(ctx, "tenant-p2-test", []uuid.UUID{uuid.New()}, admin.UFISRule, draft.ID)
	if !errors.Is(err, admin.ErrUFISVersionNotFound) || hidden.ID != uuid.Nil {
		t.Fatalf("cross-company GetVersion=%#v err=%v", hidden, err)
	}
	var active bool
	if err := pool.QueryRow(ctx, `SELECT is_active FROM ufis_financial_rules WHERE id=$1`, draft.ID).Scan(&active); err != nil || active {
		t.Fatalf("draft active=%v err=%v; want inactive draft", active, err)
	}
	if _, err := store.Transition(ctx, "tenant-p2-test", []uuid.UUID{companyID}, admin.UFISRule,
		draft.ID, "PUBLISH", "creator", "CONFIG_ADMIN", "self approval"); !errors.Is(err, admin.ErrUFISStateConflict) {
		t.Fatalf("self-approval error = %v", err)
	}
	published, err := store.Transition(ctx, "tenant-p2-test", []uuid.UUID{companyID}, admin.UFISRule,
		draft.ID, "PUBLISH", "approver", "CONFIG_ADMIN", "reviewed")
	if err != nil || published.Status != "PUBLISHED" || published.ApprovedBy != "approver" {
		t.Fatalf("publish result=%#v err=%v", published, err)
	}
	if err := pool.QueryRow(ctx, `SELECT is_active FROM ufis_financial_rules WHERE id=$1`, draft.ID).Scan(&active); err != nil || !active {
		t.Fatalf("published active=%v err=%v", active, err)
	}
	for _, mutation := range []string{
		`UPDATE ufis_financial_rules SET reason_code='TAMPERED' WHERE id='` + draft.ID.String() + `'`,
		`UPDATE ufis_financial_rules SET is_active=FALSE WHERE id='` + draft.ID.String() + `'`,
		`DELETE FROM ufis_financial_rules WHERE id='` + draft.ID.String() + `'`,
	} {
		_, err := pool.Exec(ctx, mutation)
		requireSQLState(t, err, "55000")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('ufis.admin_lifecycle_action','RETIRE',true)`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE ufis_financial_rules SET is_active=FALSE WHERE id=$1`, draft.ID); err == nil {
		t.Fatal("published UFIS update bypassed immutability trigger using a session setting")
	} else {
		requireSQLState(t, err, "55000")
	}
	_ = tx.Rollback(ctx)

	successorDefinition := ruleAdminDefinition("sale-rule", "2", companyID, from, nil)
	successor, err := store.CreateDraft(ctx, admin.UFISRule, successorDefinition, "author-b", "CONFIG_ADMIN", "corrected rule", &draft.ID)
	if err != nil {
		t.Fatalf("create superseding draft: %v", err)
	}
	publishedSuccessor, err := store.Transition(ctx, "tenant-p2-test", []uuid.UUID{companyID}, admin.UFISRule,
		successor.ID, "PUBLISH", "approver-b", "CONFIG_ADMIN", "superseding publication")
	if err != nil || publishedSuccessor.Status != "PUBLISHED" {
		t.Fatalf("publish successor=%#v err=%v", publishedSuccessor, err)
	}
	previous, err := store.GetVersion(ctx, "tenant-p2-test", []uuid.UUID{companyID}, admin.UFISRule, draft.ID)
	if err != nil || previous.Status != "SUPERSEDED" {
		t.Fatalf("previous version=%#v err=%v", previous, err)
	}
	rulesStore, err := orchestrationpostgres.NewRulesStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	effectiveRule, err := rulesStore.EffectiveRule(ctx, rules.Scope{
		TenantID: "tenant-p2-test", CompanyID: companyID,
	}, "SALE_REVENUE", from.Add(time.Minute))
	if err != nil || effectiveRule.Version != "2" {
		t.Fatalf("effective rule after supersession=%#v err=%v; want version 2", effectiveRule, err)
	}
	if err := pool.QueryRow(ctx, `SELECT is_active FROM ufis_financial_rules WHERE id=$1`, draft.ID).Scan(&active); err != nil || !active {
		t.Fatalf("superseded immutable rule active=%v err=%v; lifecycle status must control selection", active, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE ufis_admin_version_events SET reason='rewritten' WHERE version_id=$1`, draft.ID); err == nil {
		t.Fatal("admin lifecycle events accepted UPDATE")
	} else {
		requireSQLState(t, err, "55000")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM ufis_admin_version_events WHERE version_id=$1`, draft.ID); err == nil {
		t.Fatal("admin lifecycle events accepted DELETE")
	} else {
		requireSQLState(t, err, "55000")
	}

	audit, err := securitypostgres.NewAuditStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	if err := audit.Append(ctx, security.AuditRecord{
		ID: uuid.New(), ActorID: "approver-b", ActorRole: security.RoleConfigAdmin, TenantID: "tenant-p2-test",
		Action: "UFIS_VERSION_PUBLISHED", TargetType: "ufis_version", TargetID: draft.ID.String(),
		Reason: "database audit test", OccurredAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("append P4 audit record: %v", err)
	}
	for _, mutation := range []string{
		`UPDATE audit_records SET reason='rewritten' WHERE target_id='` + draft.ID.String() + `'`,
		`DELETE FROM audit_records WHERE target_id='` + draft.ID.String() + `'`,
	} {
		_, err := pool.Exec(ctx, mutation)
		requireSQLState(t, err, "55000")
	}
}

func TestUFISAdminRetireAndRepublishAsNewVersion(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	store, err := NewUFISAdminStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	companyID := uuid.New()
	from := time.Now().UTC().Add(-time.Hour).Truncate(time.Microsecond)
	old, err := store.CreateDraft(ctx, admin.UFISMapping, mappingAdminDefinition("sale-map", "1", companyID, from, nil),
		"creator", "CONFIG_ADMIN", "initial mapping", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Transition(ctx, "tenant-p2-test", []uuid.UUID{companyID}, admin.UFISMapping,
		old.ID, "PUBLISH", "approver", "CONFIG_ADMIN", "published"); err != nil {
		t.Fatal(err)
	}
	for _, mutation := range []string{
		`UPDATE ufis_accounting_mappings SET description='TAMPERED' WHERE id='` + old.ID.String() + `'`,
		`DELETE FROM ufis_accounting_mappings WHERE id='` + old.ID.String() + `'`,
	} {
		_, err := pool.Exec(ctx, mutation)
		requireSQLState(t, err, "55000")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM ufis_admin_versions WHERE version_id=$1`, old.ID); err == nil {
		t.Fatal("admin version registry accepted DELETE")
	} else {
		requireSQLState(t, err, "55000")
	}
	retired, err := store.Transition(ctx, "tenant-p2-test", []uuid.UUID{companyID}, admin.UFISMapping,
		old.ID, "RETIRE", "operator", "CONFIG_ADMIN", "effective immediately due to correction")
	if err != nil || retired.Status != "RETIRED" || retired.RetiredAt == nil {
		t.Fatalf("retire result=%#v err=%v", retired, err)
	}
	var active bool
	if err := pool.QueryRow(ctx, `SELECT is_active FROM ufis_accounting_mappings WHERE id=$1`, old.ID).Scan(&active); err != nil || !active {
		t.Fatalf("retired immutable mapping active=%v err=%v; lifecycle status must control selection", active, err)
	}
	mappingStore, err := orchestrationpostgres.NewIdentityMappingStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mappingStore.EffectiveDerivedMapping(ctx, identity.TenantContext{
		TenantID: "tenant-p2-test", CompanyID: companyID,
	}, "SALE_REVENUE", time.Now().UTC()); !errors.Is(err, mapping.ErrDerivedMappingNotFound) {
		t.Fatalf("retired mapping remained effective: %v", err)
	}
	newFrom := time.Now().UTC().Add(time.Hour).Truncate(time.Microsecond)
	republished, err := store.CreateDraft(ctx, admin.UFISMapping, mappingAdminDefinition("sale-map", "2", companyID, newFrom, nil),
		"republisher", "CONFIG_ADMIN", "republication with a new effective window", &old.ID)
	if err != nil {
		t.Fatalf("republish draft: %v", err)
	}
	if republished.ID == old.ID || republished.Status != "DRAFT" {
		t.Fatalf("republished version was not a new draft: %#v", republished)
	}
	if _, err := store.Transition(ctx, "tenant-p2-test", []uuid.UUID{companyID}, admin.UFISMapping,
		republished.ID, "PUBLISH", "approver-2", "CONFIG_ADMIN", "republished as new version"); err != nil {
		t.Fatalf("publish republished version: %v", err)
	}
	retained, err := store.GetVersion(ctx, "tenant-p2-test", []uuid.UUID{companyID}, admin.UFISMapping, old.ID)
	if err != nil || retained.Status != "RETIRED" {
		t.Fatalf("retired historical version changed on republish: %#v err=%v", retained, err)
	}
}

func TestUFISAdminEmergencySuspendAndResumeKeepsDefinitionImmutable(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	store, err := NewUFISAdminStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	companyID := uuid.New()
	from := time.Now().UTC().Add(-time.Hour).Truncate(time.Microsecond)
	draft, err := store.CreateDraft(ctx, admin.UFISMapping,
		mappingAdminDefinition("emergency-map", "1", companyID, from, nil),
		"creator", "CONFIG_ADMIN", "initial mapping", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Transition(ctx, "tenant-p2-test", []uuid.UUID{companyID}, admin.UFISMapping,
		draft.ID, "PUBLISH", "approver", "CONFIG_ADMIN", "reviewed"); err != nil {
		t.Fatal(err)
	}
	mappingStore, err := orchestrationpostgres.NewIdentityMappingStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	tenant := identity.TenantContext{TenantID: "tenant-p2-test", CompanyID: companyID}
	if _, err := mappingStore.EffectiveDerivedMapping(ctx, tenant, "SALE_REVENUE", time.Now().UTC()); err != nil {
		t.Fatalf("published mapping was not effective: %v", err)
	}
	suspended, err := store.Transition(ctx, "tenant-p2-test", []uuid.UUID{companyID}, admin.UFISMapping,
		draft.ID, "SUSPEND", "operator", "CONFIG_ADMIN", "emergency review")
	if err != nil || suspended.Status != "SUSPENDED" {
		t.Fatalf("suspend result=%#v err=%v", suspended, err)
	}
	if _, err := mappingStore.EffectiveDerivedMapping(ctx, tenant, "SALE_REVENUE", time.Now().UTC()); !errors.Is(err, mapping.ErrDerivedMappingNotFound) {
		t.Fatalf("suspended mapping remained effective: %v", err)
	}
	var active bool
	if err := pool.QueryRow(ctx, `SELECT is_active FROM ufis_accounting_mappings WHERE id=$1`, draft.ID).Scan(&active); err != nil || !active {
		t.Fatalf("suspension mutated immutable definition active=%v err=%v", active, err)
	}
	resumed, err := store.Transition(ctx, "tenant-p2-test", []uuid.UUID{companyID}, admin.UFISMapping,
		draft.ID, "RESUME", "reviewer", "CONFIG_ADMIN", "emergency review cleared")
	if err != nil || resumed.Status != "PUBLISHED" {
		t.Fatalf("resume result=%#v err=%v", resumed, err)
	}
	if _, err := mappingStore.EffectiveDerivedMapping(ctx, tenant, "SALE_REVENUE", time.Now().UTC()); err != nil {
		t.Fatalf("resumed mapping was not effective: %v", err)
	}
	var eventCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ufis_admin_version_events WHERE version_id=$1 AND action IN ('SUSPENDED','RESUMED')`, draft.ID).Scan(&eventCount); err != nil || eventCount != 2 {
		t.Fatalf("suspend/resume audit events=%d err=%v", eventCount, err)
	}
}

func ruleAdminDefinition(ruleID, version string, company uuid.UUID, from time.Time, to *time.Time) json.RawMessage {
	raw, _ := json.Marshal(admin.FinancialRuleDefinition{
		RuleID: ruleID, Version: version, NameAr: "قاعدة", Description: "test rule", EventCode: "SALE_REVENUE",
		EligibilityPredicate: json.RawMessage(`{}`), RecognitionBasis: "IFRS_15", MeasurementBasis: "TRANSACTION_AMOUNT",
		ReasonCode: "SALE_RECOGNIZED", Outcome: "SINGLE_DERIVATION", ReversalPolicy: "NONE",
		Scope:         admin.UFISScope{Type: "COMPANY", TenantID: "tenant-p2-test", CompanyID: &company},
		EffectiveFrom: from, EffectiveTo: to,
	})
	return raw
}

func mappingAdminDefinition(mappingID, version string, company uuid.UUID, from time.Time, to *time.Time) json.RawMessage {
	template, _ := json.Marshal(map[string]any{
		"journal_id":        uuid.NewString(),
		"debit_account_id":  uuid.NewString(),
		"credit_account_id": uuid.NewString(),
	})
	raw, _ := json.Marshal(admin.AccountingMappingDefinition{
		MappingID: mappingID, Version: version, FinancialEventCode: "SALE_REVENUE", NameAr: "خريطة",
		Description: "test mapping", JournalTemplate: template, FunctionalCurrency: "SAR",
		Scope:         admin.UFISScope{Type: "COMPANY", TenantID: "tenant-p2-test", CompanyID: &company},
		EffectiveFrom: from, EffectiveTo: to,
	})
	return raw
}

func requireSQLState(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected PostgreSQL SQLSTATE %s", want)
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != want {
		t.Fatalf("error=%v; want SQLSTATE %s", err, want)
	}
}
