package schema

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestLoadUpMigrationsOrdersRepoMigrations(t *testing.T) {
	migrationsDir := filepath.Join("..", "..", "..", "..", "migrations")
	migrations, err := LoadUpMigrations(migrationsDir)
	if err != nil {
		t.Fatalf("LoadUpMigrations failed: %v", err)
	}
	if len(migrations) < 13 {
		t.Fatalf("expected at least 13 up migrations, got %d", len(migrations))
	}
	if migrations[0].Version != "000001" {
		t.Fatalf("expected first migration version 000001, got %s", migrations[0].Version)
	}
	for i := 1; i < len(migrations); i++ {
		if migrations[i].Version <= migrations[i-1].Version {
			t.Fatalf("migrations out of order: %s <= %s", migrations[i].Version, migrations[i-1].Version)
		}
	}
}

func TestLoadUpMigrationsRejectsDuplicateAndMalformed(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "000001_init.up.sql"), []byte("SELECT 1;"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "000001_dup.up.sql"), []byte("SELECT 2;"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadUpMigrations(dir); err == nil {
		t.Fatal("expected duplicate version error, got nil")
	}

	dir2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir2, "badname.up.sql"), []byte("SELECT 1;"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadUpMigrations(dir2); err == nil {
		t.Fatal("expected malformed filename error, got nil")
	}
}

func TestApplyUpMigrationsIdempotentLiveDB(t *testing.T) {
	dsn := os.Getenv("INTEGRATION_DB_DSN")
	if dsn == "" {
		t.Skip("INTEGRATION_DB_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()

	migrations, err := LoadUpMigrations(filepath.Join("..", "..", "..", "..", "migrations"))
	if err != nil {
		t.Fatalf("LoadUpMigrations: %v", err)
	}
	if _, err := ApplyUpMigrations(ctx, pool, migrations); err != nil {
		t.Fatalf("first ApplyUpMigrations: %v", err)
	}
	second, err := ApplyUpMigrations(ctx, pool, migrations)
	if err != nil {
		t.Fatalf("second ApplyUpMigrations: %v", err)
	}
	if len(second) != 0 {
		t.Fatalf("expected 0 newly applied migrations on re-run, got %v", second)
	}
}
