package orchestration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
)

type AuditStore struct{ pool *pgxpool.Pool }

func NewAuditStore(pool *pgxpool.Pool) (*AuditStore, error) {
	if pool == nil {
		return nil, errors.New("postgres audit: pool is required")
	}
	return &AuditStore{pool: pool}, nil
}

func (s *AuditStore) Append(ctx context.Context, record security.AuditRecord) error {
	if s == nil || s.pool == nil {
		return errors.New("postgres audit: store is not configured")
	}
	if err := record.Validate(); err != nil {
		return err
	}
	if record.OccurredAt.IsZero() {
		record.OccurredAt = time.Now().UTC()
	}
	details, err := json.Marshal(security.SafeAuditDetails(record.Details))
	if err != nil {
		return fmt.Errorf("postgres audit: encode details: %w", err)
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("postgres audit: begin append: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, record.TenantID); err != nil {
		return fmt.Errorf("postgres audit: lock tenant hash chain: %w", err)
	}
	var previousHash string
	err = tx.QueryRow(ctx, `
		SELECT record_hash FROM audit_records
		WHERE tenant_id=$1 AND record_hash <> ''
		ORDER BY occurred_at DESC, id DESC LIMIT 1`, record.TenantID).Scan(&previousHash)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("postgres audit: read hash chain: %w", err)
	}
	canonical, err := json.Marshal(struct {
		ID            uuid.UUID       `json:"id"`
		ActorID       string          `json:"actor_id"`
		ActorRole     string          `json:"actor_role"`
		TenantID      string          `json:"tenant_id"`
		CompanyID     *uuid.UUID      `json:"company_id,omitempty"`
		Action        string          `json:"action"`
		TargetType    string          `json:"target_type"`
		TargetID      string          `json:"target_id"`
		Reason        string          `json:"reason,omitempty"`
		CorrelationID string          `json:"correlation_id"`
		BeforeState   json.RawMessage `json:"before_state,omitempty"`
		AfterState    json.RawMessage `json:"after_state,omitempty"`
		Details       json.RawMessage `json:"details"`
		OccurredAt    time.Time       `json:"occurred_at"`
		PreviousHash  string          `json:"previous_hash"`
	}{record.ID, record.ActorID, string(record.ActorRole), record.TenantID, record.CompanyID,
		record.Action, record.TargetType, record.TargetID, record.Reason, record.CorrelationID,
		record.BeforeState, record.AfterState, details, record.OccurredAt.UTC(), previousHash})
	if err != nil {
		return fmt.Errorf("postgres audit: encode hash input: %w", err)
	}
	digest := sha256.Sum256(canonical)
	recordHash := hex.EncodeToString(digest[:])
	_, err = tx.Exec(ctx, `
		INSERT INTO audit_records (
			id, actor_id, actor_role, tenant_id, company_id, action, target_type,
			target_id, reason, correlation_id, before_state, after_state, details,
			previous_hash, record_hash, occurred_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::jsonb,$12::jsonb,$13::jsonb,$14,$15,$16)`,
		record.ID, record.ActorID, string(record.ActorRole), record.TenantID,
		record.CompanyID, record.Action, record.TargetType, record.TargetID,
		record.Reason, record.CorrelationID, jsonNullable(record.BeforeState),
		jsonNullable(record.AfterState), string(details), previousHash, recordHash, record.OccurredAt)
	if err != nil {
		return fmt.Errorf("postgres audit: insert record: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("postgres audit: commit record: %w", err)
	}
	return nil
}

func jsonNullable(value json.RawMessage) any {
	if len(value) == 0 {
		return nil
	}
	return string(value)
}
