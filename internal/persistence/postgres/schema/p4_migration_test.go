package schema

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestP4MigrationRollsBackAndReappliesCleanly(t *testing.T) {
	pool := newIsolatedIntegrationDB(t)
	ctx := context.Background()
	// Unwind dependent migrations in reverse order before exercising P4 rollback.
	downP13, err := os.ReadFile(filepath.Join("../../../../migrations", "000011_p13_operations.down.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(downP13)); err != nil {
		t.Fatalf("rollback P13 operations migration: %v", err)
	}
	downP12, err := os.ReadFile(filepath.Join("../../../../migrations", "000010_p12_connector_framework.down.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(downP12)); err != nil {
		t.Fatalf("rollback P12 connector framework migration: %v", err)
	}
	downP11, err := os.ReadFile(filepath.Join("../../../../migrations", "000009_p11_fx_rates.down.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(downP11)); err != nil {
		t.Fatalf("rollback P11 FX migration: %v", err)
	}
	downP9, err := os.ReadFile(filepath.Join("../../../../migrations", "000008_p9_connected_system_ledgers.down.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(downP9)); err != nil {
		t.Fatalf("rollback P9 ledger authorization migration: %v", err)
	}
	downP7Reconciliation, err := os.ReadFile(filepath.Join("../../../../migrations", "000007_p7_reconciliation_items.down.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(downP7Reconciliation)); err != nil {
		t.Fatalf("rollback P7 reconciliation migration: %v", err)
	}
	downP7Admin, err := os.ReadFile(filepath.Join("../../../../migrations", "000006_p7_admin_versioning.down.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(downP7Admin)); err != nil {
		t.Fatalf("rollback P7 admin migration: %v", err)
	}
	downP6, err := os.ReadFile(filepath.Join("../../../../migrations", "000005_p6_orchestration.down.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(downP6)); err != nil {
		t.Fatalf("rollback P6 migration: %v", err)
	}
	downP5, err := os.ReadFile(filepath.Join("../../../../migrations", "000004_ufis_foundations_and_dictionaries.down.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(downP5)); err != nil {
		t.Fatalf("rollback P5 migration: %v", err)
	}
	down, err := os.ReadFile(filepath.Join("../../../../migrations", "000003_p4_reliability_governance.down.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(down)); err != nil {
		t.Fatalf("rollback P4 migration: %v", err)
	}
	up, err := os.ReadFile(filepath.Join("../../../../migrations", "000003_p4_reliability_governance.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(up)); err != nil {
		t.Fatalf("reapply P4 migration: %v", err)
	}
	upP5, err := os.ReadFile(filepath.Join("../../../../migrations", "000004_ufis_foundations_and_dictionaries.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(upP5)); err != nil {
		t.Fatalf("reapply P5 migration: %v", err)
	}
	upP6, err := os.ReadFile(filepath.Join("../../../../migrations", "000005_p6_orchestration.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(upP6)); err != nil {
		t.Fatalf("reapply P6 migration: %v", err)
	}
	upP7Admin, err := os.ReadFile(filepath.Join("../../../../migrations", "000006_p7_admin_versioning.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(upP7Admin)); err != nil {
		t.Fatalf("reapply P7 admin migration: %v", err)
	}
	upP7Reconciliation, err := os.ReadFile(filepath.Join("../../../../migrations", "000007_p7_reconciliation_items.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(upP7Reconciliation)); err != nil {
		t.Fatalf("reapply P7 reconciliation migration: %v", err)
	}
	upP9, err := os.ReadFile(filepath.Join("../../../../migrations", "000008_p9_connected_system_ledgers.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(upP9)); err != nil {
		t.Fatalf("reapply P9 ledger authorization migration: %v", err)
	}
	for _, name := range []string{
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
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, string(migration)); err != nil {
			t.Fatalf("reapply %s: %v", name, err)
		}
	}
	if err := CheckIntegrationSchema(ctx, pool); err != nil {
		t.Fatalf("P4 schema readiness after reapply: %v", err)
	}
}
