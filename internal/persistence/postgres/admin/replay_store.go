package admin

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
	"github.com/osmai4603-collab/accountant_integration/internal/orchestration"
	ingestionpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/ingestion"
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
	lifecycle, err := ingestionpostgres.NewLifecycleStore(s.pool)
	if err != nil {
		return err
	}
	_, err = lifecycle.Transition(ctx, orchestration.EventTransition{
		EventID: target.EventID, From: target.Status, To: contracts.StatusPosted,
		ExpectedVersion: target.Version, FencingToken: target.FencingToken,
		AttemptCount: 1, FailureClass: "replay", FailureMessage: "engine status confirmed posted before replay",
		EngineResult: &result,
	})
	return err
}

func (s *ReplayStore) QueueReplay(ctx context.Context, target reliability.ReplayTarget, rotateKey bool) error {
	if s == nil || s.pool == nil || target.EventID == "" || target.Version < 1 || target.FencingToken < 1 {
		return errors.New("postgres replay: valid target is required")
	}
	if target.Status != contracts.StatusTerminalFailed && target.Status != contracts.StatusEngineRejected && target.Status != contracts.StatusReconciliationRequired {
		return reliability.ErrReplayNotAllowed
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("postgres replay: begin queue: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	expectedVersion := target.Version
	if rotateKey {
		newKey := target.IdempotencyKey + ":replay:" + uuid.NewString()
		err := tx.QueryRow(ctx, `
			UPDATE inbox_events
			SET idempotency_key=$4,
			    envelope=jsonb_set(envelope, '{idempotency_key}', to_jsonb($4::text), TRUE),
			    version=version+1, updated_at=NOW()
			WHERE event_id=$1 AND tenant_id=$2 AND company_id=$3
			  AND status=$5 AND version=$6 AND fencing_token=$7
			RETURNING version`, target.EventID, target.TenantID, target.CompanyID,
			newKey, string(target.Status), target.Version, target.FencingToken).Scan(&expectedVersion)
		if errors.Is(err, pgx.ErrNoRows) {
			return orchestration.ErrStaleLease
		}
		if err != nil {
			return fmt.Errorf("postgres replay: rotate idempotency key: %w", err)
		}
	}
	to := contracts.StatusQueued
	var nextRetry any
	if target.Status == contracts.StatusReconciliationRequired {
		to = contracts.StatusRetryWait
		nextRetry = time.Now().UTC()
	}
	if err := contracts.ValidateTransition(target.Status, to); err != nil {
		return err
	}
	var version int64
	err = tx.QueryRow(ctx, `
		UPDATE inbox_events
		SET status=$2, version=version+1, retry_attempt=0, updated_at=NOW(),
		    next_retry_at=$3, lease_owner=NULL, lease_until=NULL
		WHERE event_id=$1 AND tenant_id=$4 AND company_id=$5
		  AND status=$6 AND version=$7 AND fencing_token=$8
		RETURNING version`, target.EventID, string(to), nextRetry,
		target.TenantID, target.CompanyID, string(target.Status), expectedVersion,
		target.FencingToken).Scan(&version)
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
