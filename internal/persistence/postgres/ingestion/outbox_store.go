package ingestion

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/reliability"
)

type OutboxStore struct{ pool *pgxpool.Pool }

func NewOutboxStore(pool *pgxpool.Pool) (*OutboxStore, error) {
	if pool == nil {
		return nil, errors.New("postgres outbox: pool is required")
	}
	return &OutboxStore{pool: pool}, nil
}

func (s *OutboxStore) ClaimNext(ctx context.Context, workerID string, lease time.Duration) (reliability.OutboxMessage, bool, error) {
	if s == nil || s.pool == nil || workerID == "" || lease <= 0 {
		return reliability.OutboxMessage{}, false, errors.New("postgres outbox: store, worker ID, and positive lease are required")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return reliability.OutboxMessage{}, false, fmt.Errorf("postgres outbox: begin claim: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var message reliability.OutboxMessage
	err = tx.QueryRow(ctx, `
		SELECT id, event_id, destination, payload, idempotency_key, traceparent, attempt_count, fencing_token
		FROM outbox_messages
		WHERE ((status IN ('PENDING','RETRY_WAIT') AND (next_retry_at IS NULL OR next_retry_at <= NOW()))
		   OR (status='PROCESSING' AND lease_until <= NOW()))
		ORDER BY created_at, id
		LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&message.ID, &message.EventID,
		&message.Destination, &message.Payload, &message.IdempotencyKey, &message.Traceparent, &message.AttemptCount, &message.FencingToken)
	if errors.Is(err, pgx.ErrNoRows) {
		return reliability.OutboxMessage{}, false, nil
	}
	if err != nil {
		return reliability.OutboxMessage{}, false, fmt.Errorf("postgres outbox: select pending message: %w", err)
	}
	message.AttemptCount++
	err = tx.QueryRow(ctx, `
		UPDATE outbox_messages
		SET status='PROCESSING', attempt_count=$2, lease_owner=$3,
		    lease_until=NOW()+($4 * INTERVAL '1 millisecond'),
		    fencing_token=fencing_token+1
		WHERE id=$1
		RETURNING fencing_token`, message.ID, message.AttemptCount, workerID, lease.Milliseconds()).Scan(&message.FencingToken)
	if err != nil {
		return reliability.OutboxMessage{}, false, fmt.Errorf("postgres outbox: lease message: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return reliability.OutboxMessage{}, false, fmt.Errorf("postgres outbox: commit claim: %w", err)
	}
	return message, true, nil
}

func (s *OutboxStore) MarkDelivered(ctx context.Context, id, signature, workerID string, fencingToken int64) error {
	if s == nil || s.pool == nil || id == "" || signature == "" || workerID == "" {
		return errors.New("postgres outbox: store, message ID, signature, and worker ID are required")
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE outbox_messages
		SET status='DELIVERED', delivered_at=NOW(), signature=$2,
		    lease_owner=NULL, lease_until=NULL, last_error_code=''
		WHERE id=$1 AND status='PROCESSING' AND lease_owner=$3 AND fencing_token=$4`,
		id, signature, workerID, fencingToken)
	if err != nil {
		return fmt.Errorf("postgres outbox: mark delivered: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return errors.New("postgres outbox: message lease is stale")
	}
	return nil
}

func (s *OutboxStore) MarkRetry(ctx context.Context, id string, next time.Time, code, workerID string, fencingToken int64) error {
	if s == nil || s.pool == nil || id == "" || next.IsZero() || code == "" || workerID == "" {
		return errors.New("postgres outbox: store, message ID, retry time, error code, and worker ID are required")
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE outbox_messages
		SET status='RETRY_WAIT', next_retry_at=$2, last_error_code=$3,
		    lease_owner=NULL, lease_until=NULL
		WHERE id=$1 AND status='PROCESSING' AND lease_owner=$4 AND fencing_token=$5`,
		id, next, code, workerID, fencingToken)
	if err != nil {
		return fmt.Errorf("postgres outbox: schedule retry: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return errors.New("postgres outbox: message lease is stale")
	}
	return nil
}

func (s *OutboxStore) MarkDeadLetter(ctx context.Context, id, code, workerID string, fencingToken int64) error {
	if s == nil || s.pool == nil || id == "" || code == "" || workerID == "" {
		return errors.New("postgres outbox: store, message ID, error code, and worker ID are required")
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE outbox_messages
		SET status='DEAD_LETTER', next_retry_at=NULL, last_error_code=$2,
		    lease_owner=NULL, lease_until=NULL
		WHERE id=$1 AND status='PROCESSING' AND lease_owner=$3 AND fencing_token=$4`,
		id, code, workerID, fencingToken)
	if err != nil {
		return fmt.Errorf("postgres outbox: mark dead letter: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return errors.New("postgres outbox: message lease is stale")
	}
	return nil
}
