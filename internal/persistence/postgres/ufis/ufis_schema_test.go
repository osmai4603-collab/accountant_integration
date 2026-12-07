package ufis

import (
	"context"
	schemapostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/schema"
	testutil "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/testutil"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func applyMigrationFile(t *testing.T, pool *pgxpool.Pool, name string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("../../../../migrations", name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	if _, err := pool.Exec(context.Background(), string(raw)); err != nil {
		t.Fatalf("apply %s: %v", name, err)
	}
}

func requireUfisTables(t *testing.T, pool *pgxpool.Pool, want bool) {
	t.Helper()
	tables := []string{
		"ufis_knowledge_releases",
		"ufis_financial_events_catalog",
		"ufis_financial_rules",
		"ufis_accounting_mappings",
		"derivation_decisions",
		"derived_financial_events",
	}
	for _, table := range tables {
		var present bool
		if err := pool.QueryRow(context.Background(),
			`SELECT to_regclass(current_schema() || '.' || $1) IS NOT NULL`, table).Scan(&present); err != nil {
			t.Fatalf("inspect %s: %v", table, err)
		}
		if present != want {
			t.Fatalf("table %s present = %v, want %v", table, present, want)
		}
	}
}

func insertUfisParentEvent(t *testing.T, pool *pgxpool.Pool, eventID, status string) string {
	t.Helper()
	companyID := uuid.NewString()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO inbox_events (
			event_id, event_type, schema_version, tenant_id, company_id, source_system,
			source_event_id, correlation_id, idempotency_key, occurred_at, effective_at,
			status, raw_payload, envelope, payload_digest, raw_payload_bytes
		) VALUES ($1,'commerce.sale.completed','1.0','tenant-p5',$2,'pos',$1,$1,$1,now(),now(),
			$3,'{}'::jsonb,'{}'::jsonb,repeat('a',64),convert_to('{}','UTF8'))`,
		eventID, companyID, status)
	if err != nil {
		t.Fatalf("insert parent event %s: %v", eventID, err)
	}
	return companyID
}

func insertUfisKnowledgeRelease(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	id := uuid.NewString()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO ufis_knowledge_releases (
			id, release_code, event_dictionary_version, data_dictionary_version,
			financial_rules_version, accounting_mapping_version, contract_schema_version,
			scope_type, effective_from, created_by, approved_by
		) VALUES ($1,'REL-P5','ed-1','dd-1','fr-1','am-1','cs-1','GLOBAL',now(),'tester','approver')`, id)
	if err != nil {
		t.Fatalf("insert knowledge release: %v", err)
	}
	return id
}

func insertUfisDecision(t *testing.T, pool *pgxpool.Pool, parentID, releaseID, subKey, outcome string, count int) string {
	t.Helper()
	id := uuid.NewString()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO derivation_decisions (
			id, parent_event_id, parent_idempotency_key, sub_idempotency_key,
			outcome, derived_count, rule_id, rule_version, reason_code,
			knowledge_release_id, event_dictionary_version, data_dictionary_version,
			contract_schema_version, decided_at
		) VALUES ($1,$2,$2,$3,$4,$5,'rule-1','1','reason-1',$6,'ed-1','dd-1','cs-1',now())`,
		id, parentID, subKey, outcome, count, releaseID)
	if err != nil {
		t.Fatalf("insert decision (%s, %q): %v", outcome, subKey, err)
	}
	return id
}

func insertDerivedEvent(t *testing.T, pool *pgxpool.Pool, parentID, companyID, releaseID, decisionID, subKey string, seq int) string {
	t.Helper()
	id := uuid.NewString()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO derived_financial_events (
			derived_event_id, parent_event_id, parent_idempotency_key, sub_idempotency_key,
			tenant_id, company_id, financial_event_code, source_line_key, semantic_target_key,
			derived_seq, rule_id, rule_version, knowledge_release_id,
			event_dictionary_version, data_dictionary_version, contract_schema_version,
			derivation_decision_id, derived_status, currency, amount, occurred_at, effective_at
		) VALUES ($1,$2,$2,$3,'tenant-p5',$4,'SALE_REVENUE','line-1','REVENUE',$5,
			'rule-1','1',$6,'ed-1','dd-1','cs-1',$7,'PENDING','SAR',115.00,now(),now())`,
		id, parentID, subKey, companyID, seq, releaseID, decisionID)
	if err != nil {
		t.Fatalf("insert derived event (%s): %v", subKey, err)
	}
	return id
}

func TestP5MigrationRollsBackAndReappliesCleanly(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	requireUfisTables(t, pool, true)

	applyMigrationFile(t, pool, "000014_outbox_fencing_and_terminal_status.down.sql")
	applyMigrationFile(t, pool, "000013_p19_inbox_events_pagination_index.down.sql")
	applyMigrationFile(t, pool, "000012_p15_connector_pull_leases.down.sql")
	applyMigrationFile(t, pool, "000011_p13_operations.down.sql")
	applyMigrationFile(t, pool, "000010_p12_connector_framework.down.sql")
	applyMigrationFile(t, pool, "000009_p11_fx_rates.down.sql")
	applyMigrationFile(t, pool, "000008_p9_connected_system_ledgers.down.sql")
	applyMigrationFile(t, pool, "000007_p7_reconciliation_items.down.sql")
	applyMigrationFile(t, pool, "000006_p7_admin_versioning.down.sql")
	applyMigrationFile(t, pool, "000005_p6_orchestration.down.sql")
	applyMigrationFile(t, pool, "000004_ufis_foundations_and_dictionaries.down.sql")
	requireUfisTables(t, pool, false)

	applyMigrationFile(t, pool, "000004_ufis_foundations_and_dictionaries.up.sql")
	applyMigrationFile(t, pool, "000005_p6_orchestration.up.sql")
	applyMigrationFile(t, pool, "000006_p7_admin_versioning.up.sql")
	applyMigrationFile(t, pool, "000007_p7_reconciliation_items.up.sql")
	applyMigrationFile(t, pool, "000008_p9_connected_system_ledgers.up.sql")
	applyMigrationFile(t, pool, "000009_p11_fx_rates.up.sql")
	applyMigrationFile(t, pool, "000010_p12_connector_framework.up.sql")
	applyMigrationFile(t, pool, "000011_p13_operations.up.sql")
	applyMigrationFile(t, pool, "000012_p15_connector_pull_leases.up.sql")
	applyMigrationFile(t, pool, "000013_p19_inbox_events_pagination_index.up.sql")

	ctxCheck, cancelCheck := context.WithTimeout(context.Background(), 30*time.Second)
	if err := schemapostgres.CheckIntegrationSchema(ctxCheck, pool); err == nil {
		cancelCheck()
		t.Fatal("CheckIntegrationSchema should fail before 000014 is applied")
	}
	cancelCheck()

	applyMigrationFile(t, pool, "000014_outbox_fencing_and_terminal_status.up.sql")
	applyMigrationFile(t, pool, "000015_convoy_unblock_audit.up.sql")
	applyMigrationFile(t, pool, "000016_engine_submission_failure_details.up.sql")
	applyMigrationFile(t, pool, "000017_outbox_fencing_token.up.sql")
	requireUfisTables(t, pool, true)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := schemapostgres.CheckIntegrationSchema(ctx, pool); err != nil {
		t.Fatalf("P5 schema readiness after reapply: %v", err)
	}
}

func TestP5NoFinancialImpactRequiresDecisionEvidence(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	ctx := context.Background()
	testutil.InsertUFISParentEvent(t, pool, "evt-no-impact", "PROCESSING")

	if _, err := pool.Exec(ctx, `UPDATE inbox_events SET status='NO_FINANCIAL_IMPACT' WHERE event_id='evt-no-impact'`); err == nil {
		t.Fatal("NO_FINANCIAL_IMPACT without a derivation decision was accepted")
	}

	releaseID := testutil.InsertUFISKnowledgeRelease(t, pool)
	testutil.InsertUFISDecision(t, pool, "evt-no-impact", releaseID, "", "NO_FINANCIAL_IMPACT", 0)

	if _, err := pool.Exec(ctx, `UPDATE inbox_events SET status='NO_FINANCIAL_IMPACT' WHERE event_id='evt-no-impact'`); err != nil {
		t.Fatalf("NO_FINANCIAL_IMPACT with decision evidence rejected: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE inbox_events SET status='PROCESSING' WHERE event_id='evt-no-impact'`); err == nil {
		t.Fatal("NO_FINANCIAL_IMPACT was allowed to leave its terminal state")
	}
}

func TestP5SemanticIdentityUniquenessAndOrdering(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	ctx := context.Background()
	companyID := testutil.InsertUFISParentEvent(t, pool, "evt-derived", "PROCESSING")
	releaseID := testutil.InsertUFISKnowledgeRelease(t, pool)

	decisionA := testutil.InsertUFISDecision(t, pool, "evt-derived", releaseID, "sub-a", "SINGLE_DERIVATION", 1)
	testutil.InsertDerivedEvent(t, pool, "evt-derived", companyID, releaseID, decisionA, "sub-a", 0)

	duplicate := `
		INSERT INTO derived_financial_events (
			derived_event_id, parent_event_id, parent_idempotency_key, sub_idempotency_key,
			tenant_id, company_id, financial_event_code, source_line_key, semantic_target_key,
			derived_seq, rule_id, rule_version, knowledge_release_id,
			event_dictionary_version, data_dictionary_version, contract_schema_version,
			derivation_decision_id, derived_status, currency, amount, occurred_at, effective_at
		) VALUES ($1,'evt-derived','evt-derived','sub-a','tenant-p5',$2,'SALE_REVENUE','line-1','REVENUE',99,
			'rule-1','1',$3,'ed-1','dd-1','cs-1',$4,'PENDING','SAR',115.00,now(),now())`
	if _, err := pool.Exec(ctx, duplicate, uuid.NewString(), companyID, releaseID, decisionA); err == nil {
		t.Fatal("duplicate semantic sub-idempotency key was accepted; DerivedSeq must not repair identity")
	}

	decisionB := testutil.InsertUFISDecision(t, pool, "evt-derived", releaseID, "sub-b", "SINGLE_DERIVATION", 1)
	testutil.InsertDerivedEvent(t, pool, "evt-derived", companyID, releaseID, decisionB, "sub-b", 7)
}

func TestP5DecisionShapeAndEffectiveWindowConstraints(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	ctx := context.Background()
	testutil.InsertUFISParentEvent(t, pool, "evt-shape", "PROCESSING")
	releaseID := testutil.InsertUFISKnowledgeRelease(t, pool)

	badShape := `
		INSERT INTO derivation_decisions (
			id, parent_event_id, parent_idempotency_key, sub_idempotency_key,
			outcome, derived_count, rule_id, rule_version, reason_code,
			knowledge_release_id, event_dictionary_version, data_dictionary_version,
			contract_schema_version, decided_at
		) VALUES ($1,'evt-shape','evt-shape','','NO_FINANCIAL_IMPACT',1,'rule-1','1','reason-1',$2,'ed-1','dd-1','cs-1',now())`
	if _, err := pool.Exec(ctx, badShape, uuid.NewString(), releaseID); err == nil {
		t.Fatal("NO_FINANCIAL_IMPACT with derived_count 1 was accepted")
	}

	blankEvidence := `
		INSERT INTO derivation_decisions (
			id, parent_event_id, parent_idempotency_key, sub_idempotency_key,
			outcome, derived_count, rule_id, rule_version, reason_code,
			knowledge_release_id, event_dictionary_version, data_dictionary_version,
			contract_schema_version, decided_at
		) VALUES ($1,'evt-shape','evt-shape','','NO_FINANCIAL_IMPACT',0,' ','1','reason-1',$2,'ed-1','dd-1','cs-1',now())`
	if _, err := pool.Exec(ctx, blankEvidence, uuid.NewString(), releaseID); err == nil {
		t.Fatal("blank rule id was accepted as decision evidence")
	}

	firstRule := `
		INSERT INTO ufis_financial_rules (
			id, rule_id, version, name_ar, description, event_code, eligibility_predicate,
			recognition_basis, measurement_basis, reason_code, outcome, reversal_policy,
			scope_type, effective_from, effective_to, created_by
		) VALUES ($1,$2,'1','n','d','SALE_REVENUE','{}'::jsonb,'rb','mb','reason-1',
			'SINGLE_DERIVATION','NONE','GLOBAL',$3,$4,'tester')`
	if _, err := pool.Exec(ctx, firstRule, uuid.NewString(), "rule-a",
		time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("insert first rule window: %v", err)
	}
	if _, err := pool.Exec(ctx, firstRule, uuid.NewString(), "rule-b",
		time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)); err == nil {
		t.Fatal("overlapping active rule windows were accepted")
	}
	if _, err := pool.Exec(ctx, firstRule, uuid.NewString(), "rule-c",
		time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("adjacent non-overlapping window rejected: %v", err)
	}
}
