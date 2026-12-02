package postgres

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestP4MigrationRollsBackAndReappliesCleanly(t *testing.T) {
	pool := newIsolatedIntegrationDB(t)
	ctx := context.Background()
	down, err := os.ReadFile(filepath.Join("../../../migrations", "000003_p4_reliability_governance.down.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(down)); err != nil {
		t.Fatalf("rollback P4 migration: %v", err)
	}
	up, err := os.ReadFile(filepath.Join("../../../migrations", "000003_p4_reliability_governance.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(up)); err != nil {
		t.Fatalf("reapply P4 migration: %v", err)
	}
	if err := CheckIntegrationSchema(ctx, pool); err != nil {
		t.Fatalf("P4 schema readiness after reapply: %v", err)
	}
}
