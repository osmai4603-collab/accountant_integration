package postgres

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

const migrationAdvisoryLockID int64 = 7283910451234

// MigrationFile represents a single forward SQL migration script.
type MigrationFile struct {
	Version string
	Name    string
	Path    string
	SQL     string
}

// MigrationStatus summarizes applied and pending migration versions.
type MigrationStatus struct {
	Applied []string
	Pending []string
}

// LoadUpMigrations reads and sorts all *.up.sql files from dir.
func LoadUpMigrations(dir string) ([]MigrationFile, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, errors.New("postgres: migrations directory is required")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("postgres: read migrations directory %q: %w", dir, err)
	}

	var files []MigrationFile
	seenVersions := make(map[string]struct{})
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".up.sql") {
			continue
		}
		version, name, err := parseMigrationFilename(entry.Name())
		if err != nil {
			return nil, err
		}
		if _, exists := seenVersions[version]; exists {
			return nil, fmt.Errorf("postgres: duplicate migration version %q", version)
		}
		seenVersions[version] = struct{}{}

		fullPath := filepath.Join(dir, entry.Name())
		raw, err := os.ReadFile(fullPath)
		if err != nil {
			return nil, fmt.Errorf("postgres: read migration %q: %w", fullPath, err)
		}
		if strings.TrimSpace(string(raw)) == "" {
			return nil, fmt.Errorf("postgres: migration %q is empty", fullPath)
		}
		files = append(files, MigrationFile{
			Version: version,
			Name:    name,
			Path:    fullPath,
			SQL:     string(raw),
		})
	}

	sort.Slice(files, func(i, j int) bool {
		return files[i].Version < files[j].Version
	})
	return files, nil
}

func parseMigrationFilename(filename string) (version string, name string, err error) {
	base := strings.TrimSuffix(filename, ".up.sql")
	idx := strings.IndexByte(base, '_')
	if idx <= 0 || idx == len(base)-1 {
		return "", "", fmt.Errorf("postgres: invalid migration filename %q (expected <version>_<name>.up.sql)", filename)
	}
	return base[:idx], base[idx+1:], nil
}

// ApplyUpMigrations acquires a session-level PostgreSQL advisory lock, ensures
// schema_migrations exists, and applies only unapplied migrations in order.
func ApplyUpMigrations(ctx context.Context, pool *pgxpool.Pool, migrations []MigrationFile) ([]string, error) {
	if pool == nil {
		return nil, errors.New("postgres: integration pool is required")
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("postgres: acquire migration connection: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", migrationAdvisoryLockID); err != nil {
		return nil, fmt.Errorf("postgres: acquire migration advisory lock: %w", err)
	}
	defer func() {
		_, _ = conn.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", migrationAdvisoryLockID)
	}()

	if err := ensureSchemaMigrationsTable(ctx, conn); err != nil {
		return nil, err
	}
	appliedSet, err := loadAppliedVersions(ctx, conn)
	if err != nil {
		return nil, err
	}

	var newlyApplied []string
	for _, m := range migrations {
		if _, ok := appliedSet[m.Version]; ok {
			continue
		}
		tx, err := conn.Begin(ctx)
		if err != nil {
			return newlyApplied, fmt.Errorf("postgres: begin migration %s: %w", m.Version, err)
		}
		if _, err := tx.Exec(ctx, m.SQL); err != nil {
			_ = tx.Rollback(ctx)
			return newlyApplied, fmt.Errorf("postgres: execute migration %s (%s): %w", m.Version, m.Name, err)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations (version) VALUES ($1)", m.Version); err != nil {
			_ = tx.Rollback(ctx)
			return newlyApplied, fmt.Errorf("postgres: record migration %s: %w", m.Version, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return newlyApplied, fmt.Errorf("postgres: commit migration %s: %w", m.Version, err)
		}
		appliedSet[m.Version] = struct{}{}
		newlyApplied = append(newlyApplied, m.Version)
	}
	return newlyApplied, nil
}

// InspectMigrationStatus returns applied and pending migration versions.
func InspectMigrationStatus(ctx context.Context, pool *pgxpool.Pool, migrations []MigrationFile) (MigrationStatus, error) {
	if pool == nil {
		return MigrationStatus{}, errors.New("postgres: integration pool is required")
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return MigrationStatus{}, fmt.Errorf("postgres: acquire migration connection: %w", err)
	}
	defer conn.Release()

	if err := ensureSchemaMigrationsTable(ctx, conn); err != nil {
		return MigrationStatus{}, err
	}
	appliedSet, err := loadAppliedVersions(ctx, conn)
	if err != nil {
		return MigrationStatus{}, err
	}

	var status MigrationStatus
	for _, m := range migrations {
		if _, ok := appliedSet[m.Version]; ok {
			status.Applied = append(status.Applied, m.Version)
		} else {
			status.Pending = append(status.Pending, m.Version)
		}
	}
	return status, nil
}

func ensureSchemaMigrationsTable(ctx context.Context, conn *pgxpool.Conn) error {
	_, err := conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)`)
	if err != nil {
		return fmt.Errorf("postgres: ensure schema_migrations table: %w", err)
	}
	return nil
}

func loadAppliedVersions(ctx context.Context, conn *pgxpool.Conn) (map[string]struct{}, error) {
	rows, err := conn.Query(ctx, "SELECT version FROM schema_migrations ORDER BY version")
	if err != nil {
		return nil, fmt.Errorf("postgres: query schema_migrations: %w", err)
	}
	defer rows.Close()

	applied := make(map[string]struct{})
	for rows.Next() {
		var version string
		if err := rows.Scan(&version); err != nil {
			return nil, fmt.Errorf("postgres: scan schema_migrations: %w", err)
		}
		applied[version] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate schema_migrations: %w", err)
	}
	return applied, nil
}
