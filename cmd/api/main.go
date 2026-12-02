package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"

	"github.com/osmai4603-collab/accountant_integration/internal/config"
	"github.com/osmai4603-collab/accountant_integration/internal/observability"
	"github.com/osmai4603-collab/accountant_integration/internal/server"
)

func main() {
	if err := run(); err != nil {
		observability.NewLogger("accountant-integration-api", "error").
			Error("API exited with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load("accountant-integration-api")
	if err != nil {
		return err
	}
	logger := observability.NewLogger(cfg.ServiceName, cfg.LogLevel)

	// TODO(P2-01): replace with integrationDB.Ping(ctx) once the pgxpool is
	// initialized. Until then the critical dependency check is a no-op.
	readinessCheck := func(context.Context) error { return nil }
	health := server.NewHealthRegistry(cfg.ServiceName, readinessCheck)

	mux := http.NewServeMux()
	health.Register(mux, "/livez", "/readyz", "/startupz")
	health.Register(mux, "/v1/health/live", "/v1/health/ready", "")

	mux.HandleFunc("POST /v1/inbound/{connector}/events", func(w http.ResponseWriter, r *http.Request) {
		// TODO(Stage 3): Authenticate source, validate envelope, persist to Inbox, return 202 Accepted.
		writeJSON(w, http.StatusNotImplemented, map[string]string{
			"error": "inbound ingestion not yet implemented",
		})
	})

	// Cleanup hooks are registered in creation order and executed in reverse.
	// TODO(P2-01): register the IntegrationDB pool closer before this logger hook.
	cleanup := []server.CleanupFunc{
		func(context.Context) error {
			logger.Info("API cleanup complete")
			return nil
		},
	}

	return server.RunHTTPServer(context.Background(), cfg, logger, mux, health, cleanup...)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
