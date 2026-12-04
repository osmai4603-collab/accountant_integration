package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/admin"
	"github.com/osmai4603-collab/accountant_integration/internal/config"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/gateway"
	"github.com/osmai4603-collab/accountant_integration/internal/observability"
	postgresstore "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres"
	"github.com/osmai4603-collab/accountant_integration/internal/reconciliation"
	"github.com/osmai4603-collab/accountant_integration/internal/reliability"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
	"github.com/osmai4603-collab/accountant_integration/internal/server"
	enginepostgres "github.com/osmai4603-collab/accountant_engine/storage/postgres"
)

// Control Plane entrypoint (§2.10): isolated from Data Plane (cmd/api) and
// never imports accountant_engine/pkg/sdk directly.
func main() {
	if err := run(); err != nil {
		observability.NewLogger("accountant-integration-admin", "error").
			Error("Admin exited with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load("accountant-integration-admin")
	if err != nil {
		return err
	}
	logger := observability.NewLogger(cfg.ServiceName, cfg.LogLevel)
	if strings.TrimSpace(cfg.IntegrationDSN) == "" || strings.TrimSpace(cfg.EngineDSN) == "" {
		return errors.New("admin requires INTEGRATION_DB_DSN and ENGINE_DB_DSN")
	}
	if len(cfg.AdminTokenHMACSecret) < 32 {
		return errors.New("admin requires ADMIN_TOKEN_HMAC_SECRET with at least 32 bytes")
	}
	startupCtx, cancelStartup := context.WithTimeout(context.Background(), cfg.ShutdownGrace)
	defer cancelStartup()
	integrationPool, err := pgxpool.New(startupCtx, cfg.IntegrationDSN)
	if err != nil {
		return errors.New("admin could not initialize the integration database pool")
	}
	enginePool, err := pgxpool.New(startupCtx, cfg.EngineDSN)
	if err != nil {
		integrationPool.Close()
		return errors.New("admin could not initialize the engine database pool")
	}
	if err := errors.Join(integrationPool.Ping(startupCtx), enginePool.Ping(startupCtx),
		postgresstore.CheckIntegrationSchema(startupCtx, integrationPool),
		postgresstore.CheckUFISAdminSchema(startupCtx, integrationPool)); err != nil {
		integrationPool.Close()
		enginePool.Close()
		return errors.New("admin database or integration schema is unavailable")
	}
	verifier, err := security.NewVerifier([]byte(cfg.AdminTokenHMACSecret))
	if err != nil {
		integrationPool.Close()
		enginePool.Close()
		return err
	}
	eventStore, err := postgresstore.NewAdminStore(integrationPool)
	if err != nil {
		integrationPool.Close()
		enginePool.Close()
		return err
	}
	ufisAdminStore, err := postgresstore.NewUFISAdminStore(integrationPool)
	if err != nil {
		integrationPool.Close()
		enginePool.Close()
		return err
	}
	replayStore, err := postgresstore.NewReplayStore(integrationPool)
	if err != nil {
		integrationPool.Close()
		enginePool.Close()
		return err
	}
	reconciliationStore, err := postgresstore.NewReconciliationStore(integrationPool)
	if err != nil {
		integrationPool.Close()
		enginePool.Close()
		return err
	}
	auditStore, err := postgresstore.NewAuditStore(integrationPool)
	if err != nil {
		integrationPool.Close()
		enginePool.Close()
		return err
	}
	connectorStore, err := postgresstore.NewConnectorAdminStore(integrationPool)
	if err != nil {
		integrationPool.Close()
		enginePool.Close()
		return err
	}
	connectorChecker, err := postgresstore.NewPostgresConnectorChecker(integrationPool, cfg.ConnectorTokenEncryptionKey)
	if err != nil {
		integrationPool.Close()
		enginePool.Close()
		return err
	}
	engineAdapter := enginepostgres.NewWithPool(enginePool)
	statusReader, err := gateway.NewStatusReader(engineAdapter.Ports().Events.Idempotency)
	if err != nil {
		integrationPool.Close()
		enginePool.Close()
		return err
	}
	replayService, err := reliability.NewReplayService(replayStore, statusReader)
	if err != nil {
		integrationPool.Close()
		enginePool.Close()
		return err
	}
	reconciliationEngine, err := reconciliation.NewEngine(reconciliationStore)
	if err != nil {
		integrationPool.Close()
		enginePool.Close()
		return err
	}
	adminHandler, err := admin.NewHandler(admin.Dependencies{
		Events: eventStore, Replay: replayService, Reconciliation: reconciliationEngine,
		Discrepancies: reconciliationStore, UFIS: ufisAdminStore, Connectors: connectorStore,
		ConnectorChecker: connectorChecker, Audit: auditStore, Verifier: verifier,
	})
	if err != nil {
		integrationPool.Close()
		enginePool.Close()
		return err
	}
	readinessCheck := func(ctx context.Context) error {
		checkCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		return errors.Join(integrationPool.Ping(checkCtx), enginePool.Ping(checkCtx),
			postgresstore.CheckIntegrationSchema(checkCtx, integrationPool),
			postgresstore.CheckUFISAdminSchema(checkCtx, integrationPool))
	}
	health := server.NewHealthRegistry(cfg.ServiceName, readinessCheck)

	mux := http.NewServeMux()
	health.Register(mux, "/livez", "/readyz", "/startupz")
	health.Register(mux, "/admin/v1/health/live", "/admin/v1/health/ready", "")

	adminHandler.Register(mux)

	// Cleanup hooks are registered in creation order and executed in reverse.
	cleanup := []server.CleanupFunc{
		func(context.Context) error {
			logger.Info("Admin cleanup complete")
			return nil
		},
		func(context.Context) error { enginePool.Close(); return nil },
		func(context.Context) error { integrationPool.Close(); return nil },
	}

	return server.RunHTTPServer(context.Background(), cfg, logger, mux, health, cleanup...)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
