package connectors

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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
	System        connectors.ConnectedSystem
	Settings      json.RawMessage
	ConnectorType string
}

func ListActivePullConfigs(ctx context.Context, pool *pgxpool.Pool, connectorTypes ...string) ([]ActivePullConfig, error) {
	if pool == nil {
		return nil, errors.New("postgres connector runtime: pool is required")
	}
	rows, err := pool.Query(ctx, `
		SELECT cs.id, cs.tenant_id, cs.company_id, cs.source_system, cs.system_type, cs.status,
			cs.allowed_ledger_ids, (cs.secret_ref IS NOT NULL AND cs.secret_ref <> ''),
			cs.secret_grace_until, cs.created_at, cs.updated_at, cfg.settings, cfg.connector_type
		FROM connected_systems cs
		JOIN connector_configs cfg ON cfg.connected_system_id=cs.id
		WHERE cs.status='ACTIVE' AND cfg.enabled
			AND (CARDINALITY($1::text[]) = 0 OR cfg.connector_type = ANY($1::text[]))
		ORDER BY cs.tenant_id, cs.company_id, cs.source_system,
			cfg.created_at DESC`, connectorTypes)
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
			&config.System.CreatedAt, &config.System.UpdatedAt, &config.Settings, &config.ConnectorType); err != nil {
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
