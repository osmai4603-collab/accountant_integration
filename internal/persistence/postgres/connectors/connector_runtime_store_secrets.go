package connectors

import (
	"context"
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
