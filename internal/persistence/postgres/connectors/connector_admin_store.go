package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	internalconnectors "github.com/osmai4603-collab/accountant_integration/internal/connectors"
)

type ConnectorAdminStore struct {
	pool *pgxpool.Pool
}

func NewConnectorAdminStore(pool *pgxpool.Pool) (*ConnectorAdminStore, error) {
	if pool == nil {
		return nil, errors.New("postgres connector admin: pool is required")
	}
	return &ConnectorAdminStore{pool: pool}, nil
}

func (s *ConnectorAdminStore) List(ctx context.Context, tenantID string, companyID uuid.UUID) ([]internalconnectors.ConnectedSystem, error) {
	if s == nil || s.pool == nil || strings.TrimSpace(tenantID) == "" || companyID == uuid.Nil {
		return nil, errors.New("postgres connector admin: tenant and company scope are required")
	}
	rows, err := s.pool.Query(ctx, connectorSystemSelect+`
		WHERE tenant_id=$1 AND company_id=$2
		ORDER BY source_system, id`, tenantID, companyID)
	if err != nil {
		return nil, fmt.Errorf("postgres connector admin: list systems: %w", err)
	}
	defer rows.Close()
	systems := make([]internalconnectors.ConnectedSystem, 0)
	for rows.Next() {
		system, err := scanConnectedSystem(rows)
		if err != nil {
			return nil, err
		}
		systems = append(systems, system)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres connector admin: read systems: %w", err)
	}
	return systems, nil
}

func (s *ConnectorAdminStore) Get(ctx context.Context, tenantID string, companyID, id uuid.UUID) (internalconnectors.ConnectedSystem, error) {
	if s == nil || s.pool == nil || strings.TrimSpace(tenantID) == "" || companyID == uuid.Nil || id == uuid.Nil {
		return internalconnectors.ConnectedSystem{}, internalconnectors.ErrConnectorSystemNotFound
	}
	system, err := scanConnectedSystem(s.pool.QueryRow(ctx, connectorSystemSelect+`
		WHERE tenant_id=$1 AND company_id=$2 AND id=$3`, tenantID, companyID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return internalconnectors.ConnectedSystem{}, internalconnectors.ErrConnectorSystemNotFound
	}
	return system, err
}

func (s *ConnectorAdminStore) Create(ctx context.Context, registration internalconnectors.ConnectorRegistration) (internalconnectors.ConnectedSystem, error) {
	if s == nil || s.pool == nil || registration.System.Validate() != nil ||
		strings.TrimSpace(registration.SecretRef) == "" || !json.Valid(registration.Settings) ||
		strings.TrimSpace(registration.ConnectorType) == "" {
		return internalconnectors.ConnectedSystem{}, errors.New("postgres connector admin: invalid system registration")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return internalconnectors.ConnectedSystem{}, fmt.Errorf("postgres connector admin: begin registration: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	system := registration.System
	err = tx.QueryRow(ctx, `
		INSERT INTO connected_systems (
			id, tenant_id, company_id, source_system, system_type, status, secret_ref, allowed_ledger_ids
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		RETURNING created_at, updated_at`,
		system.ID, system.TenantID, system.CompanyID, system.SourceSystem, system.SystemType,
		string(system.Status), registration.SecretRef, system.AllowedLedgerIDs).
		Scan(&system.CreatedAt, &system.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return internalconnectors.ConnectedSystem{}, internalconnectors.ErrConnectorStateConflict
		}
		return internalconnectors.ConnectedSystem{}, fmt.Errorf("postgres connector admin: insert connected system: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO connector_configs (
			id, connected_system_id, connector_type, adapter_version, settings, enabled
		) VALUES ($1,$2,$3,'1.0',$4::jsonb,TRUE)`,
		uuid.New(), system.ID, registration.ConnectorType, string(registration.Settings)); err != nil {
		return internalconnectors.ConnectedSystem{}, fmt.Errorf("postgres connector admin: insert connector config: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return internalconnectors.ConnectedSystem{}, fmt.Errorf("postgres connector admin: commit registration: %w", err)
	}
	system.SecretConfigured = true
	return system, nil
}

func (s *ConnectorAdminStore) RotateSecret(ctx context.Context, tenantID string, companyID, id uuid.UUID, newSecretRef string, graceUntil time.Time) (internalconnectors.ConnectedSystem, error) {
	if s == nil || s.pool == nil || strings.TrimSpace(tenantID) == "" || companyID == uuid.Nil ||
		id == uuid.Nil || strings.TrimSpace(newSecretRef) == "" || !graceUntil.After(time.Now()) {
		return internalconnectors.ConnectedSystem{}, errors.New("postgres connector admin: invalid secret rotation")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return internalconnectors.ConnectedSystem{}, fmt.Errorf("postgres connector admin: begin rotation: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	result, err := scanConnectedSystem(tx.QueryRow(ctx, `
		UPDATE connected_systems
		SET previous_secret_ref=secret_ref, secret_ref=$4,
		    secret_grace_until=CASE WHEN secret_ref IS NULL OR secret_ref='' THEN NULL ELSE $5::timestamptz END,
		    updated_at=NOW()
		WHERE tenant_id=$1 AND company_id=$2 AND id=$3
		RETURNING id, tenant_id, company_id, source_system, system_type, status,
			allowed_ledger_ids, (secret_ref IS NOT NULL AND secret_ref <> ''),
			secret_grace_until, created_at, updated_at`,
		tenantID, companyID, id, newSecretRef, graceUntil))
	if errors.Is(err, pgx.ErrNoRows) {
		return internalconnectors.ConnectedSystem{}, internalconnectors.ErrConnectorSystemNotFound
	}
	if err != nil {
		return internalconnectors.ConnectedSystem{}, fmt.Errorf("postgres connector admin: rotate secret reference: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return internalconnectors.ConnectedSystem{}, fmt.Errorf("postgres connector admin: commit secret rotation: %w", err)
	}
	return result, nil
}

func (s *ConnectorAdminStore) SetStatus(ctx context.Context, tenantID string, companyID, id uuid.UUID, status internalconnectors.SystemStatus) (internalconnectors.ConnectedSystem, error) {
	if s == nil || s.pool == nil || strings.TrimSpace(tenantID) == "" || companyID == uuid.Nil || id == uuid.Nil ||
		(status != internalconnectors.SystemActive && status != internalconnectors.SystemSuspended) {
		return internalconnectors.ConnectedSystem{}, errors.New("postgres connector admin: invalid status transition")
	}
	system, err := scanConnectedSystem(s.pool.QueryRow(ctx, `
		UPDATE connected_systems
		SET status=$4, updated_at=NOW()
		WHERE tenant_id=$1 AND company_id=$2 AND id=$3
		RETURNING id, tenant_id, company_id, source_system, system_type, status,
			allowed_ledger_ids, (secret_ref IS NOT NULL AND secret_ref <> ''),
			secret_grace_until, created_at, updated_at`,
		tenantID, companyID, id, string(status)))
	if errors.Is(err, pgx.ErrNoRows) {
		return internalconnectors.ConnectedSystem{}, internalconnectors.ErrConnectorSystemNotFound
	}
	return system, err
}

const connectorSystemSelect = `
	SELECT id, tenant_id, company_id, source_system, system_type, status,
		allowed_ledger_ids, (secret_ref IS NOT NULL AND secret_ref <> ''),
		secret_grace_until, created_at, updated_at
	FROM connected_systems `

type connectorSystemScanner interface {
	Scan(...any) error
}

func scanConnectedSystem(scanner connectorSystemScanner) (internalconnectors.ConnectedSystem, error) {
	var system internalconnectors.ConnectedSystem
	var status string
	if err := scanner.Scan(&system.ID, &system.TenantID, &system.CompanyID, &system.SourceSystem,
		&system.SystemType, &status, &system.AllowedLedgerIDs, &system.SecretConfigured,
		&system.SecretGraceUntil, &system.CreatedAt, &system.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return internalconnectors.ConnectedSystem{}, pgx.ErrNoRows
		}
		return internalconnectors.ConnectedSystem{}, fmt.Errorf("postgres connector admin: scan system: %w", err)
	}
	system.Status = internalconnectors.SystemStatus(status)
	return system, nil
}

type PostgresConnectorChecker struct {
	pool               *pgxpool.Pool
	tokenEncryptionKey []byte
}

func NewPostgresConnectorChecker(pool *pgxpool.Pool, tokenEncryptionKey []byte) (*PostgresConnectorChecker, error) {
	if pool == nil {
		return nil, errors.New("postgres connector checker: pool is required")
	}
	if len(tokenEncryptionKey) != 0 && len(tokenEncryptionKey) != 32 {
		return nil, errors.New("postgres connector checker: token encryption key must be 32 bytes")
	}
	return &PostgresConnectorChecker{pool: pool, tokenEncryptionKey: append([]byte(nil), tokenEncryptionKey...)}, nil
}

func (c *PostgresConnectorChecker) CheckSystem(ctx context.Context, system internalconnectors.ConnectedSystem) error {
	if c == nil || c.pool == nil {
		return errors.New("postgres connector checker: checker is not configured")
	}
	var kind string
	var settings json.RawMessage
	err := c.pool.QueryRow(ctx, `
		SELECT cfg.connector_type, cfg.settings
		FROM connector_configs cfg
		JOIN connected_systems cs ON cs.id=cfg.connected_system_id
		WHERE cs.id=$1 AND cs.tenant_id=$2 AND cs.company_id=$3 AND cfg.enabled
		ORDER BY cfg.created_at DESC LIMIT 1`, system.ID, system.TenantID, system.CompanyID).
		Scan(&kind, &settings)
	if errors.Is(err, pgx.ErrNoRows) {
		return internalconnectors.ErrConnectorSystemNotFound
	}
	if err != nil {
		return fmt.Errorf("postgres connector checker: load connector configuration: %w", err)
	}
	switch kind {
	case "WEBHOOK":
		var secretRef *string
		if err := c.pool.QueryRow(ctx, `
			SELECT secret_ref FROM connected_systems
			WHERE id=$1 AND tenant_id=$2 AND company_id=$3 AND status='ACTIVE'`,
			system.ID, system.TenantID, system.CompanyID).Scan(&secretRef); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return internalconnectors.ErrConnectorSystemNotFound
			}
			return fmt.Errorf("postgres connector checker: load webhook secret reference: %w", err)
		}
		if secretRef != nil && strings.TrimSpace(*secretRef) != "" {
			if _, err := (EnvSecretRefResolver{}).Resolve(ctx, *secretRef); err != nil {
				return err
			}
			return nil
		}
		if _, err := (internalconnectors.EnvSecretProvider{}).Secret(ctx, system.SourceSystem); err != nil {
			return err
		}
		return nil
	case "BATCH_FILE":
		if _, err := NewConnectorFileImportStore(c.pool); err != nil {
			return err
		}
		return c.pool.Ping(ctx)
	case "REST_PULL":
	default:
		return errors.New("postgres connector checker: unsupported connector type")
	}
	var config struct {
		BaseURL      string   `json:"base_url"`
		CheckURL     string   `json:"check_url"`
		AllowedHosts []string `json:"allowed_hosts"`
		RequireHTTPS bool     `json:"require_https"`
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
	if err := json.Unmarshal(settings, &config); err != nil {
		return fmt.Errorf("postgres connector checker: decode connector settings: %w", err)
	}
	restConfig := internalconnectors.RESTPullConfig{
		BaseURL: config.BaseURL, CheckURL: config.CheckURL, AllowedHosts: config.AllowedHosts,
		RequireHTTPS: true, Mapper: func(json.RawMessage) (internalconnectors.InboundRecord, error) {
			return internalconnectors.InboundRecord{}, errors.New("connector check does not map records")
		},
	}
	if config.OAuth != nil {
		if len(c.tokenEncryptionKey) != 32 {
			return errors.New("postgres connector checker: OAuth check requires CONNECTOR_TOKEN_ENCRYPTION_KEY")
		}
		resolver := EnvSecretRefResolver{}
		clientSecret, err := resolver.Resolve(ctx, config.OAuth.ClientSecretRef)
		if err != nil {
			return fmt.Errorf("postgres connector checker: OAuth client secret reference is unavailable: %w", err)
		}
		initialRefresh := ""
		if config.OAuth.InitialRefreshTokenRef != "" {
			refresh, err := resolver.Resolve(ctx, config.OAuth.InitialRefreshTokenRef)
			if err != nil {
				return fmt.Errorf("postgres connector checker: OAuth refresh token reference is unavailable: %w", err)
			}
			initialRefresh = string(refresh)
		}
		cipher, err := internalconnectors.NewAESGCMTokenCipher(c.tokenEncryptionKey)
		if err != nil {
			return err
		}
		tokenStore, err := NewPostgresOAuthTokenStore(c.pool, cipher)
		if err != nil {
			return err
		}
		tokenManager, err := internalconnectors.NewOAuth2TokenManager(internalconnectors.OAuth2Config{
			SystemID: system.ID, TokenURL: config.OAuth.TokenURL, AllowedHosts: config.OAuth.AllowedHosts,
			ClientID: config.OAuth.ClientID, ClientSecret: string(clientSecret),
			InitialRefreshToken: initialRefresh, Scope: config.OAuth.Scope,
			Grant: internalconnectors.OAuthGrant(config.OAuth.Grant),
		}, tokenStore)
		if err != nil {
			return fmt.Errorf("postgres connector checker: invalid OAuth configuration: %w", err)
		}
		restConfig.BearerToken = tokenManager.AccessToken
	}
	connector, err := internalconnectors.NewRESTPullConnector(restConfig)
	if err != nil {
		return fmt.Errorf("postgres connector checker: configure REST connector: %w", err)
	}
	return connector.Check(ctx)
}
