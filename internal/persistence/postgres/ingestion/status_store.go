package ingestion

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/ingestion"
)

type StatusStore struct {
	pool *pgxpool.Pool
}

func NewStatusStore(pool *pgxpool.Pool) (*StatusStore, error) {
	if pool == nil {
		return nil, errors.New("postgres status: pool is required")
	}
	return &StatusStore{pool: pool}, nil
}

func (s *StatusStore) LookupStatus(ctx context.Context, query ingestion.StatusQuery) (ingestion.StatusResult, error) {
	if s == nil || s.pool == nil {
		return ingestion.StatusResult{}, errors.New("postgres status: store is not configured")
	}
	if strings.TrimSpace(query.TenantID) == "" || query.CompanyID == uuid.Nil ||
		strings.TrimSpace(query.SourceSystem) == "" || strings.TrimSpace(query.EventID) == "" {
		return ingestion.StatusResult{}, ingestion.ErrStatusNotFound
	}

	var result ingestion.StatusResult
	var status string
	var postedEntryID string
	err := s.pool.QueryRow(ctx, `
		SELECT e.event_id, e.status, e.correlation_id,
		       COALESCE((
		         SELECT s.engine_entry_id::text
		         FROM engine_submissions s
		         WHERE s.event_id = e.event_id
		           AND s.status = 'POSTED'
		           AND s.engine_entry_id IS NOT NULL
		         ORDER BY s.updated_at DESC, s.submitted_at DESC
		         LIMIT 1
		       ), '')
		FROM inbox_events e
		WHERE e.event_id = $1
		  AND e.tenant_id = $2
		  AND e.company_id = $3
		  AND e.source_system = $4`,
		strings.TrimSpace(query.EventID),
		strings.TrimSpace(query.TenantID),
		query.CompanyID,
		strings.TrimSpace(query.SourceSystem),
	).Scan(&result.EventID, &status, &result.CorrelationID, &postedEntryID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ingestion.StatusResult{}, ingestion.ErrStatusNotFound
	}
	if err != nil {
		return ingestion.StatusResult{}, fmt.Errorf("postgres status: lookup event status: %w", err)
	}
	result.Status = contracts.EventStatus(status)
	// Only expose posted_entry_id when the event is actually POSTED.
	if result.Status == contracts.StatusPosted {
		result.PostedEntryID = strings.TrimSpace(postedEntryID)
	}
	return result, nil
}
