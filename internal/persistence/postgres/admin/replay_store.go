package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
	"github.com/osmai4603-collab/accountant_integration/internal/orchestration"
	"github.com/osmai4603-collab/accountant_integration/internal/reliability"
)

type ReplayStore struct{ pool *pgxpool.Pool }

func NewReplayStore(pool *pgxpool.Pool) (*ReplayStore, error) {
	if pool == nil {
		return nil, errors.New("postgres replay: pool is required")
	}
	return &ReplayStore{pool: pool}, nil
}

func (s *ReplayStore) LoadReplayTarget(ctx context.Context, tenantID string, companyID uuid.UUID, eventID string) (reliability.ReplayTarget, error) {
	if s == nil || s.pool == nil || tenantID == "" || companyID == uuid.Nil || eventID == "" {
		return reliability.ReplayTarget{}, reliability.ErrReplayTargetNotFound
	}
	var target reliability.ReplayTarget
	var status string
	err := s.pool.QueryRow(ctx, `
		SELECT event_id, tenant_id, company_id, source_system, idempotency_key,
		       status, version, fencing_token
		FROM inbox_events
		WHERE event_id=$1 AND tenant_id=$2 AND company_id=$3`,
		eventID, tenantID, companyID).Scan(&target.EventID, &target.TenantID,
		&target.CompanyID, &target.SourceSystem, &target.IdempotencyKey,
		&status, &target.Version, &target.FencingToken)
	if errors.Is(err, pgx.ErrNoRows) {
		return reliability.ReplayTarget{}, reliability.ErrReplayTargetNotFound
	}
	if err != nil {
		return reliability.ReplayTarget{}, fmt.Errorf("postgres replay: load scoped target: %w", err)
	}
	target.Status = contracts.EventStatus(status)
	return target, nil
}

func (s *ReplayStore) MarkReplayPosted(ctx context.Context, target reliability.ReplayTarget, result port.EngineResult) error {
	if s == nil || s.pool == nil || target.EventID == "" || result.Status != port.StatusPosted || result.EntryID == "" {
		return errors.New("postgres replay: confirmed posted result and target are required")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("postgres replay: begin mark posted: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := contracts.ValidateTransition(target.Status, contracts.StatusPosted); err != nil {
		return err
	}
	var version int64
	err = tx.QueryRow(ctx, `
		UPDATE inbox_events
		SET status=$2, version=version+1, updated_at=NOW(),
		    lease_owner=NULL, lease_until=NULL, next_retry_at=NULL
		WHERE event_id=$1 AND status=$3 AND version=$4 AND fencing_token=$5
		RETURNING version`, target.EventID, string(contracts.StatusPosted), string(target.Status),
		target.Version, target.FencingToken).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return orchestration.ErrStaleLease
	}
	if err != nil {
		return fmt.Errorf("postgres replay: mark posted transition: %w", err)
	}
	if err := s.recordAttemptAndSubmission(ctx, tx, target, result); err != nil {
		return err
	}
	if err := s.enqueueTerminalNotification(ctx, tx, target.EventID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("postgres replay: commit mark posted: %w", err)
	}
	return nil
}

func (s *ReplayStore) recordAttemptAndSubmission(ctx context.Context, tx pgx.Tx, target reliability.ReplayTarget, result port.EngineResult) error {
	var correlationID string
	if err := tx.QueryRow(ctx, `SELECT correlation_id FROM inbox_events WHERE event_id=$1`, target.EventID).Scan(&correlationID); err != nil {
		return fmt.Errorf("postgres replay: load correlation id: %w", err)
	}
	attemptCount := int64(1)
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(attempt_no),0)+1 FROM event_processing_attempts WHERE event_id=$1`, target.EventID).Scan(&attemptCount); err != nil {
		return fmt.Errorf("postgres replay: compute attempt no: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO event_processing_attempts (
			id, event_id, attempt_no, stage, outcome, error_class, error_message,
			correlation_id, started_at, finished_at
		) VALUES ($1,$2,$3,'POSTED','POSTED',NULL,NULL,$4,NOW(),NOW())`,
		uuid.NewString(), target.EventID, attemptCount, correlationID); err != nil {
		return fmt.Errorf("postgres replay: record attempt: %w", err)
	}
	var idempotencyKey, currency string
	var amount *string
	if err := tx.QueryRow(ctx, `
		SELECT q.idempotency_key,
		       (SELECT n.canonical_event #>> '{totals,total,amount}' FROM normalization_records n WHERE n.event_id=q.event_id ORDER BY n.created_at DESC LIMIT 1),
		       (SELECT n.canonical_event #>> '{currency}' FROM normalization_records n WHERE n.event_id=q.event_id ORDER BY n.created_at DESC LIMIT 1)
		FROM inbox_events q WHERE q.event_id=$1`, target.EventID).Scan(&idempotencyKey, &amount, &currency); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("postgres replay: load submission context: %w", err)
	}
	response := map[string]any{
		"entry_id":     result.EntryID,
		"entry_number": result.EntryNumber,
	}
	if result.FailureCode != "" {
		response["failure_code"] = result.FailureCode
	}
	if result.Message != "" {
		response["message"] = result.Message
	}
	encoded, err := json.Marshal(response)
	if err != nil {
		return fmt.Errorf("postgres replay: encode response: %w", err)
	}
	tag, err := tx.Exec(ctx, `
		UPDATE engine_submissions
		SET engine_entry_id=$3,
		    entry_number=$4,
		    status=$5,
		    amount=$6,
		    currency=$7,
		    failure_code=NULL,
		    failure_class=NULL,
		    failure_message=NULL,
		    response_summary=$8::jsonb,
		    updated_at=NOW()
		WHERE id = (
			SELECT id
			FROM engine_submissions
			WHERE event_id=$1 AND idempotency_key=$2
			ORDER BY updated_at DESC, submitted_at DESC, id DESC
			LIMIT 1
		)`,
		target.EventID, idempotencyKey, result.EntryID, result.EntryNumber, string(result.Status),
		amount, currency, string(encoded))
	if err != nil {
		return fmt.Errorf("postgres replay: record submission: %w", err)
	}
	if tag.RowsAffected() == 0 {
		if _, err := tx.Exec(ctx, `
			INSERT INTO engine_submissions (
				id, event_id, idempotency_key, engine_entry_id, entry_number, status, amount, currency,
				failure_code, failure_class, failure_message, response_summary, submitted_at, updated_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,NULL,NULL,NULL,$9::jsonb,NOW(),NOW())`,
			uuid.NewString(), target.EventID, idempotencyKey, result.EntryID, result.EntryNumber, string(result.Status),
			amount, currency, string(encoded)); err != nil {
			return fmt.Errorf("postgres replay: record submission: %w", err)
		}
	}
	return nil
}

func (s *ReplayStore) enqueueTerminalNotification(ctx context.Context, tx pgx.Tx, eventID string) error {
	if _, err := tx.Exec(ctx, `
		INSERT INTO outbox_messages (
			id, event_id, destination, payload, status, attempt_count,
			next_retry_at, created_at, idempotency_key, traceparent
		)
		SELECT $1, q.event_id, cs.notification_url,
		       jsonb_build_object('event_id', q.event_id, 'event_type', q.event_type,
		         'status', q.status, 'correlation_id', q.correlation_id,
		         'occurred_at', q.occurred_at),
		       'PENDING', 0, NOW(), NOW(), q.event_id || ':' || q.status,
		       COALESCE(q.envelope->'metadata'->>'traceparent', '')
		FROM inbox_events q
		JOIN connected_systems cs ON cs.tenant_id=q.tenant_id
		  AND cs.company_id=q.company_id AND cs.source_system=q.source_system
		WHERE q.event_id=$2 AND cs.notification_url IS NOT NULL
		ON CONFLICT (destination, idempotency_key) DO NOTHING`, uuid.NewString(), eventID); err != nil {
		return fmt.Errorf("postgres replay: enqueue terminal notification: %w", err)
	}
	return nil
}

func (s *ReplayStore) QueueReplay(ctx context.Context, req reliability.QueueReplayRequest) error {
	if s == nil || s.pool == nil || req.EventID == "" || req.TenantID == "" || req.CompanyID == uuid.Nil || req.ExpectedVersion < 1 || req.FencingToken < 1 {
		return errors.New("postgres replay: valid queue request is required")
	}
	if req.FromStatus == "" || req.ToStatus == "" {
		return errors.New("postgres replay: from/to status are required")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("postgres replay: begin queue: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	expectedVersion := req.ExpectedVersion
	if req.NewIdempotencyKey != "" {
		err := tx.QueryRow(ctx, `
			UPDATE inbox_events
			SET idempotency_key=$4,
			    envelope=jsonb_set(envelope, '{idempotency_key}', to_jsonb($4::text), TRUE),
			    version=version+1, updated_at=NOW()
			WHERE event_id=$1 AND tenant_id=$2 AND company_id=$3
			  AND status=$5 AND version=$6 AND fencing_token=$7
			RETURNING version`, req.EventID, req.TenantID, req.CompanyID,
			req.NewIdempotencyKey, string(req.FromStatus), req.ExpectedVersion, req.FencingToken).Scan(&expectedVersion)
		if errors.Is(err, pgx.ErrNoRows) {
			return orchestration.ErrStaleLease
		}
		if err != nil {
			return fmt.Errorf("postgres replay: rotate idempotency key: %w", err)
		}
	}
	var nextRetry any
	if req.NextRetryAt != nil {
		nextRetry = *req.NextRetryAt
	}
	var version int64
	err = tx.QueryRow(ctx, `
		UPDATE inbox_events
		SET status=$2, version=version+1, retry_attempt=0, updated_at=NOW(),
		    next_retry_at=$3, lease_owner=NULL, lease_until=NULL
		WHERE event_id=$1 AND tenant_id=$4 AND company_id=$5
		  AND status=$6 AND version=$7 AND fencing_token=$8
		RETURNING version`, req.EventID, string(req.ToStatus), nextRetry,
		req.TenantID, req.CompanyID, string(req.FromStatus), expectedVersion,
		req.FencingToken).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return orchestration.ErrStaleLease
	}
	if err != nil {
		return fmt.Errorf("postgres replay: queue target: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("postgres replay: commit queue: %w", err)
	}
	return nil
}
