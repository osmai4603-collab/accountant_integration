package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/config"
	"github.com/osmai4603-collab/accountant_integration/internal/connectors"
	"github.com/osmai4603-collab/accountant_integration/internal/ingestion"
	connectorpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/connectors"
	ingestionpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/ingestion"
)

type connectorRuntimeSettings struct {
	BaseURL      string   `json:"base_url"`
	CheckURL     string   `json:"check_url"`
	AllowedHosts []string `json:"allowed_hosts"`
	CursorParam  string   `json:"cursor_param"`
	RequireHTTPS bool     `json:"require_https"`
	PageLimit    int      `json:"page_limit"`
	Retries      int      `json:"retries"`
	OAuth        *struct {
		TokenURL               string   `json:"token_url"`
		AllowedHosts           []string `json:"allowed_hosts"`
		ClientID               string   `json:"client_id"`
		ClientSecretRef        string   `json:"client_secret_ref"`
		InitialRefreshTokenRef string   `json:"initial_refresh_token_ref"`
		Scope                  string   `json:"scope"`
		Grant                  string   `json:"grant"`
	} `json:"oauth,omitempty"`
}

func buildConnectorPullJobs(ctx context.Context, cfg config.Config, pool *pgxpool.Pool) ([]connectorPullJob, error) {
	factoryRegistry := connectors.NewConnectorFactoryRegistry()
	active, err := connectorpostgres.ListActivePullConfigs(ctx, pool, factoryRegistry.RegisteredTypes()...)
	if err != nil {
		return nil, err
	}
	if len(active) == 0 {
		return nil, nil
	}
	inboxStore, err := ingestionpostgres.NewInboxStore(pool)
	if err != nil {
		return nil, err
	}
	inbound, err := ingestion.NewService(inboxStore)
	if err != nil {
		return nil, err
	}
	checkpoints, err := connectorpostgres.NewConnectorCheckpointStore(pool)
	if err != nil {
		return nil, err
	}
	leases, err := connectorpostgres.NewConnectorPullLeaseStore(pool)
	if err != nil {
		return nil, err
	}
	return buildConnectorPullJobsFromActive(
		ctx,
		cfg,
		active,
		checkpoints,
		ingestionConnectorAcceptor(inbound),
		leases,
		connectorpostgres.EnvSecretRefResolver{},
		func(cipher connectors.TokenCipher) (connectors.OAuthTokenStore, error) {
			return connectorpostgres.NewPostgresOAuthTokenStore(pool, cipher)
		},
	), nil
}

func ingestionConnectorAcceptor(inbound ingestion.InboundPort) connectors.AcceptFunc {
	return func(ctx context.Context, raw connectors.RawInboundMessage, idempotencyKey string) error {
		if inbound == nil {
			return ingestion.ErrInboundNotConfigured
		}
		_, err := inbound.Accept(ctx, ingestionInboundMessage(raw), idempotencyKey)
		return err
	}
}

// ingestionInboundMessage crosses the connector-to-ingestion boundary after the
// source adapter has completed its edge concerns. Signature and timestamp stay
// owned by connectors.RawInboundMessage and are deliberately not forwarded.
func ingestionInboundMessage(raw connectors.RawInboundMessage) ingestion.InboundMessage {
	return ingestion.InboundMessage{
		SourceSystem: raw.SourceSystem,
		Body:         raw.Body,
		Traceparent:  raw.Traceparent,
		ReceivedAt:   raw.ReceivedAt,
	}
}

func buildConnectorPullJobsFromActive(
	ctx context.Context,
	cfg config.Config,
	active []connectorpostgres.ActivePullConfig,
	checkpoints connectors.CheckpointStore,
	acceptor connectors.AcceptFunc,
	leases connectors.PullLeaseStore,
	secretResolver connectorpostgres.SecretRefResolver,
	newTokenStore func(connectors.TokenCipher) (connectors.OAuthTokenStore, error),
) []connectorPullJob {
	factoryRegistry := connectors.NewConnectorFactoryRegistry()
	jobs := make([]connectorPullJob, 0, len(active))
	for _, registered := range active {
		connectorType := registered.ConnectorType
		if strings.TrimSpace(connectorType) == "" {
			connectorType = "REST_PULL"
		}
		connector, err := factoryRegistry.Create(ctx, connectorType, connectors.PullFactoryContext{
			System: registered.System, Settings: registered.Settings, EncryptionKey: cfg.ConnectorTokenEncryptionKey,
			ResolveSecret: func(ref string) ([]byte, error) {
				return secretResolver.Resolve(ctx, ref)
			},
			NewTokenStore: newTokenStore,
		})
		if err != nil {
			slog.Warn("worker skipped connector that could not be created",
				"source_system", registered.System.SourceSystem, "error_type", fmt.Sprintf("%T", err))
			continue
		}
		runner, err := connectors.NewPullRunner(registered.System.ID, connector, checkpoints, acceptor)
		if err != nil {
			slog.Warn("worker skipped connector with unavailable pull runner",
				"source_system", registered.System.SourceSystem, "error_type", fmt.Sprintf("%T", err))
			continue
		}
		jobs = append(jobs, connectorPullJob{
			source: registered.System.SourceSystem, runner: runner,
			systemID: registered.System.ID, leases: leases,
		})
	}
	return jobs
}

func applyLedgerID(raw json.RawMessage, ledgerID string) ([]byte, error) {
	var event map[string]json.RawMessage
	if json.Unmarshal(raw, &event) != nil {
		return nil, errors.New("REST record must be a JSON object")
	}
	if event == nil {
		return nil, errors.New("REST record must be a JSON object")
	}
	encoded, err := json.Marshal(ledgerID)
	if err != nil {
		return nil, fmt.Errorf("encode REST ledger ID: %w", err)
	}
	event["ledger_id"] = encoded
	body, err := json.Marshal(event)
	if err != nil {
		return nil, fmt.Errorf("encode REST event: %w", err)
	}
	return body, nil
}
