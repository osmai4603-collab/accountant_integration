package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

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
	active, err := connectorpostgres.ListActivePullConfigs(ctx, pool)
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
	jobs := make([]connectorPullJob, 0, len(active))
	for _, registered := range active {
		var settings connectorRuntimeSettings
		decoder := json.NewDecoder(strings.NewReader(string(registered.Settings)))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&settings); err != nil {
			slog.Warn("worker skipped connector with invalid REST settings",
				"source_system", registered.System.SourceSystem, "error_type", fmt.Sprintf("%T", err))
			continue
		}
		if !settings.RequireHTTPS || len(settings.AllowedHosts) == 0 {
			slog.Warn("worker skipped insecure connector configuration",
				"source_system", registered.System.SourceSystem)
			continue
		}
		restConfig := connectors.RESTPullConfig{
			BaseURL: settings.BaseURL, CheckURL: settings.CheckURL, AllowedHosts: settings.AllowedHosts,
			CursorParam: settings.CursorParam, RequireHTTPS: true, PageLimit: settings.PageLimit,
			Retries: settings.Retries,
			Mapper: func(raw json.RawMessage) (connectors.InboundRecord, error) {
				var event struct {
					TenantID       string `json:"tenant_id"`
					CompanyID      string `json:"company_id"`
					LedgerID       string `json:"ledger_id"`
					SourceEventID  string `json:"source_event_id"`
					IdempotencyKey string `json:"idempotency_key"`
				}
				if err := json.Unmarshal(raw, &event); err != nil {
					return connectors.InboundRecord{}, errors.New("REST record is not a valid JSON event")
				}
				if event.TenantID != registered.System.TenantID || event.CompanyID != registered.System.CompanyID.String() {
					return connectors.InboundRecord{}, errors.New("REST record does not match the registered tenant and company")
				}
				ledgerID := strings.TrimSpace(event.LedgerID)
				if ledgerID == "" {
					if len(registered.System.AllowedLedgerIDs) != 1 {
						return connectors.InboundRecord{}, errors.New("REST record must identify one of the registered allowed ledgers")
					}
					ledgerID = registered.System.AllowedLedgerIDs[0]
				}
				allowedLedger := false
				for _, allowed := range registered.System.AllowedLedgerIDs {
					if ledgerID == allowed {
						allowedLedger = true
						break
					}
				}
				if !allowedLedger {
					return connectors.InboundRecord{}, errors.New("REST record ledger is not allowed for the connected system")
				}
				key := strings.TrimSpace(event.IdempotencyKey)
				if key == "" {
					key = strings.TrimSpace(event.SourceEventID)
				}
				if key == "" {
					return connectors.InboundRecord{}, errors.New("REST record requires idempotency_key or source_event_id")
				}
				body, err := applyLedgerID(raw, ledgerID)
				if err != nil {
					return connectors.InboundRecord{}, err
				}
				return connectors.InboundRecord{
					Message: connectors.RawInboundMessage{
						SourceSystem: registered.System.SourceSystem,
						Body:         body,
						ReceivedAt:   time.Now().UTC(),
					},
					IdempotencyKey: key,
				}, nil
			},
		}
		if settings.OAuth != nil {
			if len(cfg.ConnectorTokenEncryptionKey) != 32 {
				slog.Warn("worker skipped OAuth connector with missing token encryption key",
					"source_system", registered.System.SourceSystem)
				continue
			}
			clientSecret, err := secretResolver.Resolve(ctx, settings.OAuth.ClientSecretRef)
			if err != nil {
				slog.Warn("worker skipped OAuth connector with unavailable client secret",
					"source_system", registered.System.SourceSystem, "error_type", fmt.Sprintf("%T", err))
				continue
			}
			initialRefresh := ""
			if settings.OAuth.InitialRefreshTokenRef != "" {
				refresh, err := secretResolver.Resolve(ctx, settings.OAuth.InitialRefreshTokenRef)
				if err != nil {
					slog.Warn("worker skipped OAuth connector with unavailable refresh token",
						"source_system", registered.System.SourceSystem, "error_type", fmt.Sprintf("%T", err))
					continue
				}
				initialRefresh = string(refresh)
			}
			tokenCipher, err := connectors.NewAESGCMTokenCipher(cfg.ConnectorTokenEncryptionKey)
			if err != nil {
				slog.Warn("worker skipped OAuth connector with invalid token cipher",
					"source_system", registered.System.SourceSystem, "error_type", fmt.Sprintf("%T", err))
				continue
			}
			tokenStore, err := newTokenStore(tokenCipher)
			if err != nil {
				slog.Warn("worker skipped OAuth connector with unavailable token store",
					"source_system", registered.System.SourceSystem, "error_type", fmt.Sprintf("%T", err))
				continue
			}
			tokenManager, err := connectors.NewOAuth2TokenManager(connectors.OAuth2Config{
				SystemID: registered.System.ID, TokenURL: settings.OAuth.TokenURL,
				AllowedHosts: settings.OAuth.AllowedHosts, ClientID: settings.OAuth.ClientID,
				ClientSecret: string(clientSecret), InitialRefreshToken: initialRefresh,
				Scope: settings.OAuth.Scope, Grant: connectors.OAuthGrant(settings.OAuth.Grant),
			}, tokenStore)
			if err != nil {
				slog.Warn("worker skipped OAuth connector with invalid config",
					"source_system", registered.System.SourceSystem, "error_type", fmt.Sprintf("%T", err))
				continue
			}
			restConfig.BearerToken = tokenManager.AccessToken
		}
		restConnector, err := connectors.NewRESTPullConnector(restConfig)
		if err != nil {
			slog.Warn("worker skipped invalid REST connector",
				"source_system", registered.System.SourceSystem, "error_type", fmt.Sprintf("%T", err))
			continue
		}
		runner, err := connectors.NewPullRunner(registered.System.ID, restConnector, checkpoints, acceptor)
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
