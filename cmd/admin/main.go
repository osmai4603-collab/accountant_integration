package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/admin"
	"github.com/osmai4603-collab/accountant_integration/internal/config"
	"github.com/osmai4603-collab/accountant_integration/internal/observability"
	adminpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/admin"
	connectorpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/connectors"
	reconciliationpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/reconciliation"
	schemapostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/schema"
	securitypostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/security"
	ufispostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/ufis"
	"github.com/osmai4603-collab/accountant_integration/internal/reconciliation"
	"github.com/osmai4603-collab/accountant_integration/internal/reliability"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
	"github.com/osmai4603-collab/accountant_integration/internal/server"
)

// Control Plane entrypoint (§2.10): isolated from Data Plane (cmd/api), the
// engine SDK, engine storage, and the engine database. Engine status reads go
// through the worker's internal read-only service via
// internal/engine/statusclient.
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
	if strings.TrimSpace(cfg.IntegrationDSN) == "" || strings.TrimSpace(cfg.EngineStatusBaseURL) == "" ||
		strings.TrimSpace(cfg.EngineStatusToken) == "" {
		return errors.New("admin requires INTEGRATION_DB_DSN, ENGINE_STATUS_BASE_URL, and ENGINE_STATUS_AUTH_TOKEN")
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
	engineStatus, err := openEngineStatusSource(cfg)
	if err != nil {
		integrationPool.Close()
		return err
	}
	if err := errors.Join(integrationPool.Ping(startupCtx), engineStatus.Ping(startupCtx),
		schemapostgres.CheckIntegrationSchema(startupCtx, integrationPool),
		ufispostgres.CheckUFISAdminSchema(startupCtx, integrationPool)); err != nil {
		integrationPool.Close()
		engineStatus.Close()
		return errors.New("admin dependencies are unavailable: integration database, schema, or worker engine-status service")
	}
	verifier, err := security.NewVerifier([]byte(cfg.AdminTokenHMACSecret))
	if err != nil {
		integrationPool.Close()
		engineStatus.Close()
		return err
	}
	eventStore, err := adminpostgres.NewAdminStore(integrationPool)
	if err != nil {
		integrationPool.Close()
		engineStatus.Close()
		return err
	}
	ufisAdminStore, err := ufispostgres.NewUFISAdminStore(integrationPool)
	if err != nil {
		integrationPool.Close()
		engineStatus.Close()
		return err
	}
	replayStore, err := adminpostgres.NewReplayStore(integrationPool)
	if err != nil {
		integrationPool.Close()
		engineStatus.Close()
		return err
	}
	reconciliationStore, err := reconciliationpostgres.NewReconciliationStore(integrationPool)
	if err != nil {
		integrationPool.Close()
		engineStatus.Close()
		return err
	}
	auditStore, err := securitypostgres.NewAuditStore(integrationPool)
	if err != nil {
		integrationPool.Close()
		engineStatus.Close()
		return err
	}
	connectorStore, err := connectorpostgres.NewConnectorAdminStore(integrationPool)
	if err != nil {
		integrationPool.Close()
		engineStatus.Close()
		return err
	}
	connectorChecker, err := connectorpostgres.NewPostgresConnectorChecker(integrationPool, cfg.ConnectorTokenEncryptionKey)
	if err != nil {
		integrationPool.Close()
		engineStatus.Close()
		return err
	}
	replayService, err := reliability.NewReplayService(replayStore, engineStatus.StatusReader())
	if err != nil {
		integrationPool.Close()
		engineStatus.Close()
		return err
	}
	reconciliationEngine, err := reconciliation.NewEngine(reconciliationStore)
	if err != nil {
		integrationPool.Close()
		engineStatus.Close()
		return err
	}
	cursorMAC := hmac.New(sha256.New, []byte(cfg.AdminTokenHMACSecret))
	cursorMAC.Write([]byte("admin.event_cursor.subkey.v1"))
	adminHandler, err := admin.NewHandler(admin.Dependencies{
		Events: eventStore, Replay: replayService, Convoy: eventStore, Reconciliation: reconciliationEngine,
		Discrepancies: reconciliationStore, UFIS: ufisAdminStore, Connectors: connectorStore,
		ConnectorChecker: connectorChecker, Audit: auditStore, Verifier: verifier,
		CursorHMACSecret: cursorMAC.Sum(nil),
	})
	if err != nil {
		integrationPool.Close()
		engineStatus.Close()
		return err
	}
	readinessCheck := func(ctx context.Context) error {
		checkCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		return errors.Join(integrationPool.Ping(checkCtx), engineStatus.Ping(checkCtx),
			schemapostgres.CheckIntegrationSchema(checkCtx, integrationPool),
			ufispostgres.CheckUFISAdminSchema(checkCtx, integrationPool))
	}
	health := server.NewHealthRegistry(cfg.ServiceName, readinessCheck)

	mux := http.NewServeMux()
	health.Register(mux, "/livez", "/readyz", "/startupz")
	health.Register(mux, "/admin/v1/health/live", "/admin/v1/health/ready", "")

	adminHandler.Register(mux)
	rateLimiter := server.NewRateLimiterWithTrustedProxies(cfg.HTTPRateLimitRPS, cfg.HTTPRateLimitBurst, cfg.HTTPTrustedProxyCIDRs)
	limitedMux := rateLimiter.Middleware(mux)

	// Cleanup hooks are registered in creation order and executed in reverse.
	cleanup := []server.CleanupFunc{
		func(context.Context) error {
			rateLimiter.Close()
			return nil
		},
		func(context.Context) error {
			logger.Info("Admin cleanup complete")
			return nil
		},
		func(context.Context) error { engineStatus.Close(); return nil },
		func(context.Context) error { integrationPool.Close(); return nil },
	}

	return server.RunHTTPServer(context.Background(), cfg, logger, limitedMux, health, cleanup...)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
