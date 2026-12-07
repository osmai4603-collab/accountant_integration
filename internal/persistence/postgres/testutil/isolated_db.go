// Package testutil provides isolated PostgreSQL fixtures for integration tests.
package testutil

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func ApplyMigrationFile(t *testing.T, pool *pgxpool.Pool, name string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("../../../../migrations", name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	if _, err := pool.Exec(context.Background(), string(raw)); err != nil {
		t.Fatalf("apply %s: %v", name, err)
	}
}

func InsertUFISParentEvent(t *testing.T, pool *pgxpool.Pool, eventID, status string) string {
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

func InsertUFISKnowledgeRelease(t *testing.T, pool *pgxpool.Pool) string {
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

func InsertUFISDecision(t *testing.T, pool *pgxpool.Pool, parentID, releaseID, subKey, outcome string, count int) string {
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

func InsertDerivedEvent(t *testing.T, pool *pgxpool.Pool, parentID, companyID, releaseID, decisionID, subKey string, seq int) string {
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

func NewIsolatedIntegrationDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("INTEGRATION_DB_DSN"))
	if dsn == "" {
		t.Skip("INTEGRATION_DB_DSN is not set; PostgreSQL integration test not run")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect integration database: %v", err)
	}
	schema := "p3_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.Exec(ctx, `CREATE SCHEMA "`+schema+`"`); err != nil {
		admin.Close()
		t.Fatalf("create isolated test schema: %v", err)
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		admin.Close()
		t.Fatalf("parse integration database config: %v", err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	config.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		_, _ = admin.Exec(ctx, `DROP SCHEMA "`+schema+`" CASCADE`)
		admin.Close()
		t.Fatalf("connect isolated test schema: %v", err)
	}
	for _, name := range []string{
		"000001_init_integration_core.up.sql",
		"000002_align_lifecycle_and_idempotency.up.sql",
		"000003_p4_reliability_governance.up.sql",
		"000004_ufis_foundations_and_dictionaries.up.sql",
		"000005_p6_orchestration.up.sql",
		"000006_p7_admin_versioning.up.sql",
		"000007_p7_reconciliation_items.up.sql",
		"000008_p9_connected_system_ledgers.up.sql",
		"000009_p11_fx_rates.up.sql",
		"000010_p12_connector_framework.up.sql",
		"000011_p13_operations.up.sql",
		"000012_p15_connector_pull_leases.up.sql",
		"000013_p19_inbox_events_pagination_index.up.sql",
		"000014_outbox_fencing_and_terminal_status.up.sql",
		"000015_convoy_unblock_audit.up.sql",
		"000016_engine_submission_failure_details.up.sql",
		"000017_outbox_fencing_token.up.sql",
	} {
		migration, err := os.ReadFile(filepath.Join("../../../../migrations", name))
		if err != nil {
			pool.Close()
			_, _ = admin.Exec(ctx, `DROP SCHEMA "`+schema+`" CASCADE`)
			admin.Close()
			t.Fatalf("read %s: %v", name, err)
		}
		if _, err := pool.Exec(ctx, string(migration)); err != nil {
			pool.Close()
			_, _ = admin.Exec(ctx, `DROP SCHEMA "`+schema+`" CASCADE`)
			admin.Close()
			t.Fatalf("apply %s: %v", name, err)
		}
	}
	t.Cleanup(func() {
		pool.Close()
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		_, _ = admin.Exec(cleanupCtx, `DROP SCHEMA "`+schema+`" CASCADE`)
		admin.Close()
	})
	return pool
}
