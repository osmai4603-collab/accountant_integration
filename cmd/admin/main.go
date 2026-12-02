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

	// TODO(Control Plane): replace with integrationDB.Ping(ctx) once the
	// pgxpool is initialized.
	readinessCheck := func(context.Context) error { return nil }
	health := server.NewHealthRegistry(cfg.ServiceName, readinessCheck)

	mux := http.NewServeMux()
	health.Register(mux, "/livez", "/readyz", "/startupz")
	health.Register(mux, "/admin/v1/health/live", "/admin/v1/health/ready", "")

	mux.HandleFunc("GET /admin/v1/events", func(w http.ResponseWriter, r *http.Request) {
		// TODO(Control Plane): Enforce RBAC/SoD + TenantScope (Anti-BOLA) before querying events.
		writeJSON(w, http.StatusNotImplemented, map[string]string{
			"error": "admin events inspection not yet implemented",
		})
	})

	// Cleanup hooks are registered in creation order and executed in reverse.
	// TODO(P4-04): register DB and audit sinks before this logger hook.
	cleanup := []server.CleanupFunc{
		func(context.Context) error {
			logger.Info("Admin cleanup complete")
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
