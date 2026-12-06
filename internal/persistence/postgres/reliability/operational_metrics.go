package reliability

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/observability"
)

type OperationalMetricsStore struct {
	pool *pgxpool.Pool
}

func NewOperationalMetricsStore(pool *pgxpool.Pool) (*OperationalMetricsStore, error) {
	if pool == nil {
		return nil, errors.New("postgres metrics: pool is required")
	}
	return &OperationalMetricsStore{pool: pool}, nil
}

func (s *OperationalMetricsStore) Snapshot(ctx context.Context) (observability.OperationalSnapshot, error) {
	if s == nil || s.pool == nil {
		return observability.OperationalSnapshot{}, errors.New("postgres metrics: store is not configured")
	}
	var snapshot observability.OperationalSnapshot
	snapshot.InboxDepth = map[string]int64{
		"ACCEPTED": 0, "QUEUED": 0, "PROCESSING": 0, "SUBMITTED": 0,
		"RETRY_WAIT": 0, "POSTED": 0, "TERMINAL_FAILED": 0, "ENGINE_REJECTED": 0,
		"RECONCILIATION_REQUIRED": 0, "PARTIALLY_POSTED": 0, "NO_FINANCIAL_IMPACT": 0,
	}
	snapshot.OutboxDepth = map[string]int64{"PENDING": 0, "PROCESSING": 0, "RETRY_WAIT": 0, "DELIVERED": 0}
	snapshot.ReconciliationRuns = make(map[string]int64)
	snapshot.ReconciliationItems = map[string]int64{"OPEN": 0, "RESOLVED": 0}

	rows, err := s.pool.Query(ctx, `SELECT status, count(*) FROM inbox_events GROUP BY status`)
	if err != nil {
		return observability.OperationalSnapshot{}, fmt.Errorf("postgres metrics: query inbox depth: %w", err)
	}
	for rows.Next() {
		var status string
		var count int64
		if err := rows.Scan(&status, &count); err != nil {
			rows.Close()
			return observability.OperationalSnapshot{}, fmt.Errorf("postgres metrics: read inbox depth: %w", err)
		}
		snapshot.InboxDepth[status] = count
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return observability.OperationalSnapshot{}, fmt.Errorf("postgres metrics: iterate inbox depth: %w", err)
	}
	rows.Close()

	rows, err = s.pool.Query(ctx, `SELECT status, count(*) FROM outbox_messages GROUP BY status`)
	if err != nil {
		return observability.OperationalSnapshot{}, fmt.Errorf("postgres metrics: query outbox depth: %w", err)
	}
	for rows.Next() {
		var status string
		var count int64
		if err := rows.Scan(&status, &count); err != nil {
			rows.Close()
			return observability.OperationalSnapshot{}, fmt.Errorf("postgres metrics: read outbox depth: %w", err)
		}
		snapshot.OutboxDepth[status] = count
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return observability.OperationalSnapshot{}, fmt.Errorf("postgres metrics: iterate outbox depth: %w", err)
	}
	rows.Close()

	err = s.pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM dead_letter_events),
			(SELECT count(*)::double precision / 300
			 FROM inbox_events WHERE received_at >= NOW() - INTERVAL '5 minutes'),
			COALESCE((SELECT avg(EXTRACT(EPOCH FROM (finished_at - started_at)))
			 FROM event_processing_attempts
			 WHERE finished_at >= NOW() - INTERVAL '5 minutes' AND finished_at >= started_at), 0)`).Scan(
		&snapshot.DeadLetterDepth, &snapshot.EventsReceivedPerSecond, &snapshot.ProcessingDurationSecond)
	if err != nil {
		return observability.OperationalSnapshot{}, fmt.Errorf("postgres metrics: query operational totals: %w", err)
	}

	rows, err = s.pool.Query(ctx, `SELECT status, count(*) FROM reconciliation_runs GROUP BY status`)
	if err != nil {
		return observability.OperationalSnapshot{}, fmt.Errorf("postgres metrics: query reconciliation runs: %w", err)
	}
	for rows.Next() {
		var status string
		var count int64
		if err := rows.Scan(&status, &count); err != nil {
			rows.Close()
			return observability.OperationalSnapshot{}, fmt.Errorf("postgres metrics: read reconciliation runs: %w", err)
		}
		snapshot.ReconciliationRuns[status] = count
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return observability.OperationalSnapshot{}, fmt.Errorf("postgres metrics: iterate reconciliation runs: %w", err)
	}
	rows.Close()

	rows, err = s.pool.Query(ctx, `SELECT status, count(*) FROM reconciliation_items GROUP BY status`)
	if err != nil {
		return observability.OperationalSnapshot{}, fmt.Errorf("postgres metrics: query reconciliation items: %w", err)
	}
	for rows.Next() {
		var status string
		var count int64
		if err := rows.Scan(&status, &count); err != nil {
			rows.Close()
			return observability.OperationalSnapshot{}, fmt.Errorf("postgres metrics: read reconciliation items: %w", err)
		}
		snapshot.ReconciliationItems[status] = count
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return observability.OperationalSnapshot{}, fmt.Errorf("postgres metrics: iterate reconciliation items: %w", err)
	}
	rows.Close()
	return snapshot, nil
}
