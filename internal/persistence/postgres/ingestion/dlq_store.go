package ingestion

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/reliability"
)

type DLQStore struct{ pool *pgxpool.Pool }

func NewDLQStore(pool *pgxpool.Pool) (*DLQStore, error) {
	if pool == nil {
		return nil, errors.New("postgres dlq: pool is required")
	}
	return &DLQStore{pool: pool}, nil
}

func (s *DLQStore) Save(ctx context.Context, record reliability.DeadLetterRecord) error {
	if s == nil || s.pool == nil {
		return errors.New("postgres dlq: store is not configured")
	}
	if err := record.Validate(); err != nil {
		return err
	}
	history, err := json.Marshal(record.AttemptHistory)
	if err != nil {
		return fmt.Errorf("postgres dlq: encode attempt history: %w", err)
	}
	createdAt := record.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO dead_letter_events (
			id, event_id, reason, attempt_count, failure_class, failure_code,
			failure_message, attempt_history, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9)`,
		record.ID, record.EventID, record.FailureMessage, record.AttemptCount,
		record.FailureClass, record.FailureCode, record.FailureMessage, string(history), createdAt)
	if err != nil {
		return fmt.Errorf("postgres dlq: append dead letter: %w", err)
	}
	return nil
}

func (s *DLQStore) ListByEvent(ctx context.Context, eventID string) ([]reliability.DeadLetterRecord, error) {
	if s == nil || s.pool == nil || eventID == "" {
		return nil, errors.New("postgres dlq: store and event ID are required")
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, event_id, failure_class, failure_code, failure_message,
		       attempt_count, attempt_history, created_at
		FROM dead_letter_events WHERE event_id=$1 ORDER BY created_at, id`, eventID)
	if err != nil {
		return nil, fmt.Errorf("postgres dlq: list dead letters: %w", err)
	}
	defer rows.Close()
	var records []reliability.DeadLetterRecord
	for rows.Next() {
		var record reliability.DeadLetterRecord
		var history []byte
		if err := rows.Scan(&record.ID, &record.EventID, &record.FailureClass,
			&record.FailureCode, &record.FailureMessage, &record.AttemptCount,
			&history, &record.CreatedAt); err != nil {
			return nil, fmt.Errorf("postgres dlq: scan dead letter: %w", err)
		}
		if err := json.Unmarshal(history, &record.AttemptHistory); err != nil {
			return nil, fmt.Errorf("postgres dlq: decode attempt history: %w", err)
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres dlq: read dead letters: %w", err)
	}
	return records, nil
}
