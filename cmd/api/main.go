package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/osmai4603-collab/accountant_integration/internal/config"
	"github.com/osmai4603-collab/accountant_integration/internal/observability"
)

func main() {
	cfg, err := config.Load("accountant-integration-api")
	if err != nil {
		panic(err)
	}
	logger := observability.NewLogger(cfg.ServiceName, cfg.LogLevel)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/health/live", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"status":  "live",
			"service": cfg.ServiceName,
		})
	})
	mux.HandleFunc("GET /v1/health/ready", func(w http.ResponseWriter, r *http.Request) {
		// TODO(Stage 1/3): Ping Integration PostgreSQL pool when persistence is wired.
		writeJSON(w, http.StatusOK, map[string]string{
			"status":  "ready",
			"service": cfg.ServiceName,
		})
	})
	mux.HandleFunc("POST /v1/inbound/{connector}/events", func(w http.ResponseWriter, r *http.Request) {
		// TODO(Stage 3): Authenticate source, validate envelope, persist to Inbox, return 202 Accepted.
		writeJSON(w, http.StatusNotImplemented, map[string]string{
			"error": "inbound ingestion not yet implemented",
		})
	})

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Info("starting HTTP API server", "addr", cfg.HTTPAddr, "env", cfg.AppEnv)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("HTTP API server error", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down HTTP API server")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownGrace)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("HTTP API graceful shutdown failed", "error", err)
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
