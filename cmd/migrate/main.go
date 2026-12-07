package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/config"
	schemapostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/schema"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "migrate: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	dir := fs.String("dir", "migrations", "path to SQL migration files")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cmd := "up"
	if fs.NArg() > 0 {
		cmd = strings.ToLower(strings.TrimSpace(fs.Arg(0)))
	}

	cfg, err := config.Load("migrate")
	if err != nil {
		return err
	}
	dsn := strings.TrimSpace(cfg.IntegrationDSN)
	if dsn == "" {
		return errors.New("INTEGRATION_DB_DSN is required")
	}

	migrations, err := schemapostgres.LoadUpMigrations(*dir)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("connect integration database: %w", err)
	}
	defer pool.Close()

	switch cmd {
	case "up":
		applied, err := schemapostgres.ApplyUpMigrations(ctx, pool, migrations)
		if err != nil {
			return err
		}
		if len(applied) == 0 {
			fmt.Println("migrations up to date (0 applied)")
			return nil
		}
		fmt.Printf("applied %d migration(s): %s\n", len(applied), strings.Join(applied, ", "))
		return nil
	case "status":
		status, err := schemapostgres.InspectMigrationStatus(ctx, pool, migrations)
		if err != nil {
			return err
		}
		fmt.Printf("applied (%d): %s\n", len(status.Applied), strings.Join(status.Applied, ", "))
		fmt.Printf("pending (%d): %s\n", len(status.Pending), strings.Join(status.Pending, ", "))
		return nil
	default:
		return fmt.Errorf("unknown command %q (supported: up, status)", cmd)
	}
}
