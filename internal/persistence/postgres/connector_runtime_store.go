package postgres

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/connectors"
)

type ConnectorCheckpointStore struct {
	pool *pgxpool.Pool
}

type ConnectorPullLeaseStore struct {
	pool *pgxpool.Pool
}

type ActivePullConfig struct {
	System   connectors.ConnectedSystem
	Settings json.RawMessage
}

func ListActivePullConfigs(ctx context.Context, pool *pgxpool.Pool) ([]ActivePullConfig, error) {
	if pool == nil {
		return nil, errors.New("postgres connector runtime: pool is required")
	}
	rows, err := pool.Query(ctx, `
		SELECT cs.id, cs.tenant_id, cs.company_id, cs.source_system, cs.system_type, cs.status,
			cs.allowed_ledger_ids, (cs.secret_ref IS NOT NULL AND cs.secret_ref <> ''),
			cs.secret_grace_until, cs.created_at, cs.updated_at, cfg.settings
		FROM connected_systems cs
		JOIN connector_configs cfg ON cfg.connected_system_id=cs.id
		WHERE cs.status='ACTIVE' AND cfg.enabled AND cfg.connector_type='REST_PULL'
		ORDER BY cs.tenant_id, cs.company_id, cs.source_system,
			cfg.created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("postgres connector runtime: list active pull configs: %w", err)
	}
	defer rows.Close()
	configs := make([]ActivePullConfig, 0)
	seen := make(map[uuid.UUID]struct{})
	for rows.Next() {
		var config ActivePullConfig
		var status string
		if err := rows.Scan(&config.System.ID, &config.System.TenantID, &config.System.CompanyID,
			&config.System.SourceSystem, &config.System.SystemType, &status, &config.System.AllowedLedgerIDs,
			&config.System.SecretConfigured, &config.System.SecretGraceUntil,
			&config.System.CreatedAt, &config.System.UpdatedAt, &config.Settings); err != nil {
			return nil, fmt.Errorf("postgres connector runtime: scan active pull config: %w", err)
		}
		if _, exists := seen[config.System.ID]; exists {
			continue
		}
		seen[config.System.ID] = struct{}{}
		config.System.Status = connectors.SystemStatus(status)
		configs = append(configs, config)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres connector runtime: read active pull configs: %w", err)
	}
	return configs, nil
}

func NewConnectorCheckpointStore(pool *pgxpool.Pool) (*ConnectorCheckpointStore, error) {
	if pool == nil {
		return nil, errors.New("postgres connector checkpoints: pool is required")
	}
	return &ConnectorCheckpointStore{pool: pool}, nil
}

func NewConnectorPullLeaseStore(pool *pgxpool.Pool) (*ConnectorPullLeaseStore, error) {
	if pool == nil {
		return nil, errors.New("postgres connector pull leases: pool is required")
	}
	return &ConnectorPullLeaseStore{pool: pool}, nil
}

func (s *ConnectorPullLeaseStore) Claim(ctx context.Context, systemID uuid.UUID, owner string, lease time.Duration) (bool, error) {
	if s == nil || s.pool == nil || systemID == uuid.Nil || strings.TrimSpace(owner) == "" || lease <= 0 {
		return false, errors.New("postgres connector pull leases: invalid claim")
	}
	command, err := s.pool.Exec(ctx, `
		INSERT INTO connector_checkpoints (
			connected_system_id, state, pull_lease_owner, pull_lease_until
		) VALUES ($1, '{}'::jsonb, $2, NOW()+($3 * INTERVAL '1 millisecond'))
		ON CONFLICT (connected_system_id) DO UPDATE
		SET pull_lease_owner=EXCLUDED.pull_lease_owner,
			pull_lease_until=EXCLUDED.pull_lease_until
		WHERE connector_checkpoints.pull_lease_until IS NULL
		   OR connector_checkpoints.pull_lease_until <= NOW()`,
		systemID, owner, lease.Milliseconds())
	if err != nil {
		return false, fmt.Errorf("postgres connector pull leases: claim: %w", err)
	}
	return command.RowsAffected() == 1, nil
}

func (s *ConnectorPullLeaseStore) Release(ctx context.Context, systemID uuid.UUID, owner string) error {
	if s == nil || s.pool == nil || systemID == uuid.Nil || strings.TrimSpace(owner) == "" {
		return errors.New("postgres connector pull leases: invalid release")
	}
	command, err := s.pool.Exec(ctx, `
		UPDATE connector_checkpoints
		SET pull_lease_owner=NULL, pull_lease_until=NULL
		WHERE connected_system_id=$1 AND pull_lease_owner=$2`,
		systemID, owner)
	if err != nil {
		return fmt.Errorf("postgres connector pull leases: release: %w", err)
	}
	if command.RowsAffected() != 1 {
		return connectors.ErrPullLeaseInProgress
	}
	return nil
}

func (s *ConnectorCheckpointStore) Load(ctx context.Context, systemID uuid.UUID) (json.RawMessage, error) {
	if s == nil || s.pool == nil || systemID == uuid.Nil {
		return nil, errors.New("postgres connector checkpoints: system ID is required")
	}
	var state []byte
	err := s.pool.QueryRow(ctx, `SELECT state FROM connector_checkpoints WHERE connected_system_id=$1`, systemID).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) {
		return json.RawMessage(`{}`), nil
	}
	if err != nil {
		return nil, fmt.Errorf("postgres connector checkpoints: load state: %w", err)
	}
	return state, nil
}

func (s *ConnectorCheckpointStore) Save(ctx context.Context, systemID uuid.UUID, expected, next json.RawMessage) error {
	if s == nil || s.pool == nil || systemID == uuid.Nil || !jsonObject(expected) || !jsonObject(next) {
		return errors.New("postgres connector checkpoints: invalid checkpoint")
	}
	command, err := s.pool.Exec(ctx, `
		INSERT INTO connector_checkpoints (connected_system_id, state)
		SELECT $1, $3::jsonb
		WHERE $2::jsonb='{}'::jsonb
		ON CONFLICT (connected_system_id) DO UPDATE
		SET state=EXCLUDED.state, updated_at=NOW()
		WHERE connector_checkpoints.state=$2::jsonb`,
		systemID, string(expected), string(next))
	if err != nil {
		return fmt.Errorf("postgres connector checkpoints: save state: %w", err)
	}
	if command.RowsAffected() == 0 {
		return connectors.ErrCheckpointConflict
	}
	return nil
}

func jsonObject(value []byte) bool {
	if len(value) == 0 {
		return false
	}
	var decoded map[string]any
	return json.Unmarshal(value, &decoded) == nil && decoded != nil
}

func validChecksum(checksum string) bool {
	if len(checksum) != 64 || strings.ToLower(checksum) != checksum {
		return false
	}
	_, err := hex.DecodeString(checksum)
	return err == nil
}

type ConnectorFileImportStore struct {
	pool *pgxpool.Pool
}

func NewConnectorFileImportStore(pool *pgxpool.Pool) (*ConnectorFileImportStore, error) {
	if pool == nil {
		return nil, errors.New("postgres connector file imports: pool is required")
	}
	return &ConnectorFileImportStore{pool: pool}, nil
}

func (s *ConnectorFileImportStore) Claim(ctx context.Context, systemID uuid.UUID, checksum string, lease time.Duration) (uuid.UUID, error) {
	if s == nil || s.pool == nil || systemID == uuid.Nil || !validChecksum(checksum) || lease <= 0 {
		return uuid.Nil, errors.New("postgres connector file imports: invalid import claim")
	}
	token := uuid.New()
	err := s.pool.QueryRow(ctx, `
		INSERT INTO connector_file_imports (
			connected_system_id, checksum_sha256, status, import_token, lease_until
		) VALUES ($1,$2,'PROCESSING',$3,NOW()+($4 * INTERVAL '1 millisecond'))
		ON CONFLICT (connected_system_id, checksum_sha256) DO UPDATE SET
			status='PROCESSING', import_token=EXCLUDED.import_token,
			lease_until=EXCLUDED.lease_until, imported_at=NULL
		WHERE connector_file_imports.status='PROCESSING'
		  AND connector_file_imports.lease_until < NOW()
		RETURNING import_token`, systemID, checksum, token, lease.Milliseconds()).Scan(&token)
	if errors.Is(err, pgx.ErrNoRows) {
		var status string
		if queryErr := s.pool.QueryRow(ctx, `
			SELECT status FROM connector_file_imports
			WHERE connected_system_id=$1 AND checksum_sha256=$2`, systemID, checksum).Scan(&status); queryErr != nil {
			return uuid.Nil, fmt.Errorf("postgres connector file imports: inspect existing claim: %w", queryErr)
		}
		if status == "IMPORTED" {
			return uuid.Nil, connectors.ErrFileAlreadyImported
		}
		return uuid.Nil, connectors.ErrFileImportInProgress
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("postgres connector file imports: claim checksum: %w", err)
	}
	return token, nil
}

func (s *ConnectorFileImportStore) Complete(ctx context.Context, systemID uuid.UUID, checksum string, token uuid.UUID) error {
	if s == nil || s.pool == nil || systemID == uuid.Nil || token == uuid.Nil || !validChecksum(checksum) {
		return errors.New("postgres connector file imports: invalid import completion")
	}
	command, err := s.pool.Exec(ctx, `
		UPDATE connector_file_imports
		SET status='IMPORTED', imported_at=NOW(), lease_until=NOW()
		WHERE connected_system_id=$1 AND checksum_sha256=$2
		  AND import_token=$3 AND status='PROCESSING'`, systemID, checksum, token)
	if err != nil {
		return fmt.Errorf("postgres connector file imports: complete checksum: %w", err)
	}
	if command.RowsAffected() != 1 {
		return connectors.ErrFileImportInProgress
	}
	return nil
}

func (s *ConnectorFileImportStore) Release(ctx context.Context, systemID uuid.UUID, checksum string, token uuid.UUID) error {
	if s == nil || s.pool == nil || systemID == uuid.Nil || token == uuid.Nil || !validChecksum(checksum) {
		return errors.New("postgres connector file imports: invalid import release")
	}
	_, err := s.pool.Exec(ctx, `
		DELETE FROM connector_file_imports
		WHERE connected_system_id=$1 AND checksum_sha256=$2
		  AND import_token=$3 AND status='PROCESSING'`, systemID, checksum, token)
	if err != nil {
		return fmt.Errorf("postgres connector file imports: release claim: %w", err)
	}
	return nil
}

type PostgresOAuthTokenStore struct {
	pool   *pgxpool.Pool
	cipher connectors.TokenCipher
}

func NewPostgresOAuthTokenStore(pool *pgxpool.Pool, cipher connectors.TokenCipher) (*PostgresOAuthTokenStore, error) {
	if pool == nil || cipher == nil {
		return nil, errors.New("postgres OAuth token store: pool and encryption cipher are required")
	}
	return &PostgresOAuthTokenStore{pool: pool, cipher: cipher}, nil
}

func (s *PostgresOAuthTokenStore) Load(ctx context.Context, systemID uuid.UUID) (connectors.OAuthToken, error) {
	if s == nil || s.pool == nil || s.cipher == nil || systemID == uuid.Nil {
		return connectors.OAuthToken{}, errors.New("postgres OAuth token store: invalid token lookup")
	}
	var accessCipher, refreshCipher []byte
	var token connectors.OAuthToken
	err := s.pool.QueryRow(ctx, `
		SELECT access_token_ciphertext, refresh_token_ciphertext, token_type, expires_at
		FROM connector_oauth_tokens WHERE connected_system_id=$1`, systemID).
		Scan(&accessCipher, &refreshCipher, &token.TokenType, &token.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return connectors.OAuthToken{}, connectors.ErrOAuthTokenNotFound
	}
	if err != nil {
		return connectors.OAuthToken{}, fmt.Errorf("postgres OAuth token store: load token: %w", err)
	}
	access, err := s.cipher.Decrypt(accessCipher, tokenAAD(systemID, "access"))
	if err != nil {
		return connectors.OAuthToken{}, err
	}
	token.AccessToken = string(access)
	if len(refreshCipher) > 0 {
		refresh, err := s.cipher.Decrypt(refreshCipher, tokenAAD(systemID, "refresh"))
		if err != nil {
			return connectors.OAuthToken{}, err
		}
		token.RefreshToken = string(refresh)
	}
	return token, nil
}

func (s *PostgresOAuthTokenStore) Save(ctx context.Context, systemID uuid.UUID, token connectors.OAuthToken) error {
	if s == nil || s.pool == nil || s.cipher == nil || systemID == uuid.Nil ||
		token.AccessToken == "" || token.TokenType == "" || token.ExpiresAt.IsZero() {
		return errors.New("postgres OAuth token store: invalid token")
	}
	accessCipher, err := s.cipher.Encrypt([]byte(token.AccessToken), tokenAAD(systemID, "access"))
	if err != nil {
		return err
	}
	var refreshCipher []byte
	if token.RefreshToken != "" {
		refreshCipher, err = s.cipher.Encrypt([]byte(token.RefreshToken), tokenAAD(systemID, "refresh"))
		if err != nil {
			return err
		}
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO connector_oauth_tokens (
			connected_system_id, access_token_ciphertext, refresh_token_ciphertext, token_type, expires_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,NOW())
		ON CONFLICT (connected_system_id) DO UPDATE SET
			access_token_ciphertext=EXCLUDED.access_token_ciphertext,
			refresh_token_ciphertext=EXCLUDED.refresh_token_ciphertext,
			token_type=EXCLUDED.token_type, expires_at=EXCLUDED.expires_at, updated_at=NOW()`,
		systemID, accessCipher, nullableBytes(refreshCipher), token.TokenType, token.ExpiresAt)
	if err != nil {
		return fmt.Errorf("postgres OAuth token store: save token: %w", err)
	}
	return nil
}

func (s *PostgresOAuthTokenStore) Lock(ctx context.Context, systemID uuid.UUID) (func(context.Context) error, error) {
	if s == nil || s.pool == nil || systemID == uuid.Nil {
		return nil, errors.New("postgres OAuth token store: invalid token lock")
	}
	connection, err := s.pool.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("postgres OAuth token store: acquire refresh lock connection: %w", err)
	}
	if _, err := connection.Exec(ctx, `SELECT pg_advisory_lock(hashtextextended($1, 0))`, systemID.String()); err != nil {
		connection.Release()
		return nil, fmt.Errorf("postgres OAuth token store: acquire refresh lock: %w", err)
	}
	return func(unlockCtx context.Context) error {
		var unlocked bool
		err := connection.QueryRow(unlockCtx, `SELECT pg_advisory_unlock(hashtextextended($1, 0))`,
			systemID.String()).Scan(&unlocked)
		if err == nil && !unlocked {
			err = errors.New("advisory lock was not held by the connection")
		}
		if err != nil {
			closeErr := connection.Conn().Close(unlockCtx)
			connection.Release()
			return errors.Join(fmt.Errorf("postgres OAuth token store: release refresh lock: %w", err), closeErr)
		}
		connection.Release()
		return nil
	}, nil
}

func tokenAAD(systemID uuid.UUID, kind string) []byte {
	return []byte("connector-oauth:" + systemID.String() + ":" + kind)
}

func nullableBytes(value []byte) any {
	if len(value) == 0 {
		return nil
	}
	return value
}

type SecretRefResolver interface {
	Resolve(context.Context, string) ([]byte, error)
}

type EnvSecretRefResolver struct{}

var envSecretRefPattern = regexp.MustCompile(`^[A-Za-z0-9._:/-]{1,200}$`)

func (EnvSecretRefResolver) Resolve(_ context.Context, reference string) ([]byte, error) {
	if !envSecretRefPattern.MatchString(reference) {
		return nil, errors.New("postgres webhook secrets: invalid secret reference")
	}
	name := "CONNECTOR_SECRET_REF_" + strings.NewReplacer(".", "_", ":", "_", "/", "_", "-", "_").Replace(strings.ToUpper(reference))
	secret, ok := os.LookupEnv(name)
	if !ok || strings.TrimSpace(secret) == "" {
		return nil, errors.New("postgres webhook secrets: secret reference is unavailable")
	}
	return []byte(secret), nil
}

type PostgresWebhookSecretProvider struct {
	pool     *pgxpool.Pool
	resolver SecretRefResolver
	fallback connectors.SecretProvider
	now      func() time.Time
}

func NewPostgresWebhookSecretProvider(pool *pgxpool.Pool, resolver SecretRefResolver, fallback connectors.SecretProvider) (*PostgresWebhookSecretProvider, error) {
	if pool == nil || resolver == nil {
		return nil, errors.New("postgres webhook secrets: pool and secret resolver are required")
	}
	return &PostgresWebhookSecretProvider{pool: pool, resolver: resolver, fallback: fallback, now: time.Now}, nil
}

func (p *PostgresWebhookSecretProvider) Secret(ctx context.Context, sourceSystem string) ([]byte, error) {
	if p == nil || p.fallback == nil {
		return nil, errors.New("postgres webhook secrets: tenant-scoped inbound body is required")
	}
	return p.fallback.Secret(ctx, sourceSystem)
}

func (p *PostgresWebhookSecretProvider) SecretCandidates(ctx context.Context, sourceSystem string, body []byte) ([]connectors.SecretCandidate, error) {
	if p == nil || p.pool == nil || p.resolver == nil || strings.TrimSpace(sourceSystem) == "" || len(body) == 0 {
		return nil, errors.New("postgres webhook secrets: provider is not configured")
	}
	var scope struct {
		TenantID  string `json:"tenant_id"`
		CompanyID string `json:"company_id"`
	}
	if json.Unmarshal(body, &scope) != nil {
		return nil, errors.New("postgres webhook secrets: invalid tenant scope in inbound body")
	}
	companyID, companyErr := uuid.Parse(scope.CompanyID)
	if scope.TenantID == "" || companyErr != nil || companyID == uuid.Nil {
		return nil, errors.New("postgres webhook secrets: tenant-scoped inbound body is required")
	}
	return p.secretCandidatesForScope(ctx, sourceSystem, scope.TenantID, companyID, true, true)
}

func (p *PostgresWebhookSecretProvider) secretCandidatesForScope(ctx context.Context, sourceSystem, tenantID string, companyID uuid.UUID, allowLegacyFallback, allowRowFallback bool) ([]connectors.SecretCandidate, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT secret_ref, previous_secret_ref, secret_grace_until
		FROM connected_systems
		WHERE source_system=$1 AND status='ACTIVE'
		  AND tenant_id=$2 AND company_id=$3
		ORDER BY id`, sourceSystem, tenantID, nullableUUID(companyID))
	if err != nil {
		return nil, fmt.Errorf("postgres webhook secrets: load source references: %w", err)
	}
	defer rows.Close()
	candidates := make([]connectors.SecretCandidate, 0)
	now := time.Now
	if p.now != nil {
		now = p.now
	}
	for rows.Next() {
		var currentRef, previousRef *string
		var graceUntil *time.Time
		if err := rows.Scan(&currentRef, &previousRef, &graceUntil); err != nil {
			return nil, fmt.Errorf("postgres webhook secrets: scan source reference: %w", err)
		}
		candidate := connectors.SecretCandidate{}
		if currentRef != nil && *currentRef != "" {
			candidate.Current, err = p.resolver.Resolve(ctx, *currentRef)
		} else if !allowRowFallback {
			return nil, connectors.ErrUnknownConnector
		} else if p.fallback != nil {
			candidate.Current, err = p.fallback.Secret(ctx, sourceSystem)
		} else {
			err = errors.New("postgres webhook secrets: active source has no secret reference")
		}
		if err != nil {
			return nil, fmt.Errorf("postgres webhook secrets: resolve active secret: %w", err)
		}
		if previousRef != nil && *previousRef != "" && graceUntil != nil && now().Before(*graceUntil) {
			candidate.Previous, err = p.resolver.Resolve(ctx, *previousRef)
			if err != nil {
				return nil, fmt.Errorf("postgres webhook secrets: resolve previous secret: %w", err)
			}
			candidate.GraceUntil = *graceUntil
		}
		candidates = append(candidates, candidate)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres webhook secrets: read source references: %w", err)
	}
	if len(candidates) == 0 {
		if !allowLegacyFallback {
			return nil, connectors.ErrUnknownConnector
		}
		var referencesConfigured bool
		if err := p.pool.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM connected_systems
				WHERE source_system=$1 AND secret_ref IS NOT NULL AND secret_ref <> ''
			)`, sourceSystem).Scan(&referencesConfigured); err != nil {
			return nil, fmt.Errorf("postgres webhook secrets: inspect source configuration: %w", err)
		}
		if referencesConfigured {
			return nil, errors.New("postgres webhook secrets: no active source binding matches the inbound tenant scope")
		}
		if p.fallback != nil {
			secret, err := p.fallback.Secret(ctx, sourceSystem)
			if err != nil {
				return nil, fmt.Errorf("postgres webhook secrets: resolve legacy source secret: %w", err)
			}
			return []connectors.SecretCandidate{{Current: secret}}, nil
		}
		return nil, errors.New("postgres webhook secrets: no active source secret")
	}
	return candidates, nil
}

// StatusSecretCandidates resolves HMAC keys only for an active connector bound
// to the exact tenant and company. Unlike inbound ingestion's legacy fallback,
// status reads never accept an unscoped source-system environment secret.
func (p *PostgresWebhookSecretProvider) StatusSecretCandidates(ctx context.Context, sourceSystem, tenantID string, companyID uuid.UUID) ([]connectors.SecretCandidate, error) {
	if p == nil || p.pool == nil || p.resolver == nil || strings.TrimSpace(sourceSystem) == "" ||
		strings.TrimSpace(tenantID) == "" || companyID == uuid.Nil {
		return nil, errors.New("postgres webhook secrets: scoped status provider is not configured")
	}
	return p.secretCandidatesForScope(ctx, strings.TrimSpace(sourceSystem), strings.TrimSpace(tenantID), companyID, false, false)
}

func nullableUUID(value uuid.UUID) any {
	if value == uuid.Nil {
		return nil
	}
	return value
}
