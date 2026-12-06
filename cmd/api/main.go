package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/config"
	"github.com/osmai4603-collab/accountant_integration/internal/connectors"
	"github.com/osmai4603-collab/accountant_integration/internal/ingestion"
	"github.com/osmai4603-collab/accountant_integration/internal/observability"
	adminpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/admin"
	connectorpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/connectors"
	ingestionpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/ingestion"
	schemapostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/schema"
	"github.com/osmai4603-collab/accountant_integration/internal/server"
	"github.com/osmai4603-collab/accountant_integration/internal/tracecontext"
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
	if strings.TrimSpace(cfg.IntegrationDSN) == "" {
		return errors.New("API requires INTEGRATION_DB_DSN")
	}
	startupCtx, cancelStartup := context.WithTimeout(context.Background(), cfg.ShutdownGrace)
	defer cancelStartup()
	integrationPool, err := pgxpool.New(startupCtx, cfg.IntegrationDSN)
	if err != nil {
		return errors.New("API could not initialize the integration database pool")
	}
	if err := integrationPool.Ping(startupCtx); err != nil {
		integrationPool.Close()
		return errors.New("API could not connect to the integration database")
	}
	if err := schemapostgres.CheckIntegrationSchema(startupCtx, integrationPool); err != nil {
		integrationPool.Close()
		return errors.New("API integration schema is unavailable; apply the documented migrations")
	}
	inboxStore, err := ingestionpostgres.NewInboxStore(integrationPool)
	if err != nil {
		integrationPool.Close()
		return err
	}
	inbound, err := ingestion.NewService(inboxStore)
	if err != nil {
		integrationPool.Close()
		return err
	}
	secretProvider, err := connectorpostgres.NewPostgresWebhookSecretProvider(
		integrationPool, connectorpostgres.EnvSecretRefResolver{}, connectors.EnvSecretProvider{})
	if err != nil {
		integrationPool.Close()
		return err
	}
	verifier, err := connectors.NewWebhookVerifier(secretProvider)
	if err != nil {
		integrationPool.Close()
		return err
	}
	statusStore, err := adminpostgres.NewStatusStore(integrationPool)
	if err != nil {
		integrationPool.Close()
		return err
	}
	statusLookup, err := ingestion.NewStatusService(statusStore)
	if err != nil {
		integrationPool.Close()
		return err
	}
	readinessCheck := func(ctx context.Context) error {
		checkCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		return errors.Join(integrationPool.Ping(checkCtx), schemapostgres.CheckIntegrationSchema(checkCtx, integrationPool))
	}
	health := server.NewHealthRegistry(cfg.ServiceName, readinessCheck)

	mux := http.NewServeMux()
	health.Register(mux, "/livez", "/readyz", "/startupz")
	health.Register(mux, "/v1/health/live", "/v1/health/ready", "")
	mux.Handle("POST /v1/inbound/{connector}/events", inboundHandler(inbound, verifier))
	mux.Handle("GET /v1/inbound/{connector}/events/{event_id}", statusHandler(statusLookup, secretProvider))
	rateLimiter := server.NewRateLimiterWithTrustedProxies(cfg.HTTPRateLimitRPS, cfg.HTTPRateLimitBurst, cfg.HTTPTrustedProxyCIDRs)
	limitedMux := rateLimiter.Middleware(mux)

	// Cleanup hooks are registered in creation order and executed in reverse.
	cleanup := []server.CleanupFunc{
		func(context.Context) error {
			rateLimiter.Close()
			return nil
		},
		func(context.Context) error {
			logger.Info("API cleanup complete")
			return nil
		},
		func(context.Context) error {
			integrationPool.Close()
			return nil
		},
	}

	return server.RunHTTPServer(context.Background(), cfg, logger, limitedMux, health, cleanup...)
}

func inboundHandler(inbound ingestion.InboundPort, verifier *connectors.WebhookVerifier) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sourceSystem := strings.TrimSpace(r.PathValue("connector"))
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "request body is too large or unreadable"})
			return
		}
		raw := connectors.RawInboundMessage{
			SourceSystem: sourceSystem,
			Body:         body,
			Timestamp:    r.Header.Get(connectors.DefaultTimestampHeader),
			Signature:    r.Header.Get(connectors.DefaultSignatureHeader),
			Traceparent:  r.Header.Get("traceparent"),
			ReceivedAt:   time.Now().UTC(),
		}
		if !tracecontext.Valid(raw.Traceparent) {
			raw.Traceparent = ""
		}
		if err := verifier.Verify(r.Context(), raw); err != nil {
			status := http.StatusUnauthorized
			if errors.Is(err, connectors.ErrInvalidTimestamp) {
				status = http.StatusBadRequest
			}
			writeJSON(w, status, map[string]string{"error": "webhook authentication failed"})
			return
		}
		accepted, err := inbound.Accept(r.Context(), ingestion.InboundMessage{
			SourceSystem: raw.SourceSystem,
			Body:         raw.Body,
			Traceparent:  raw.Traceparent,
			ReceivedAt:   raw.ReceivedAt,
		}, r.Header.Get("Idempotency-Key"))
		if err != nil {
			switch {
			case errors.Is(err, ingestion.ErrIdempotencyConflict):
				writeJSON(w, http.StatusConflict, map[string]string{"error": "IDEMPOTENCY_PAYLOAD_MISMATCH"})
			case errors.Is(err, ingestion.ErrInvalidInbound):
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid inbound event"})
			default:
				writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "inbound event could not be durably accepted"})
			}
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{
			"event_id":       accepted.EventID,
			"correlation_id": accepted.CorrelationID,
			"status":         map[bool]string{true: "duplicate", false: "accepted"}[accepted.Duplicate],
		})
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
