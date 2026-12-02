package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/admin"
)

var ErrAdminEventNotFound = errors.New("postgres admin: scoped event not found")

type AdminStore struct{ pool *pgxpool.Pool }

func NewAdminStore(pool *pgxpool.Pool) (*AdminStore, error) {
	if pool == nil {
		return nil, errors.New("postgres admin: pool is required")
	}
	return &AdminStore{pool: pool}, nil
}

func (s *AdminStore) ListEvents(ctx context.Context, tenantID string, companyID uuid.UUID, status string, limit int) ([]admin.EventSummary, error) {
	if s == nil || s.pool == nil || tenantID == "" || companyID == uuid.Nil {
		return nil, errors.New("postgres admin: scoped event query requires tenant and company")
	}
	if limit < 1 || limit > 100 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT event_id, event_type, status, correlation_id, received_at
		FROM inbox_events
		WHERE tenant_id=$1 AND company_id=$2 AND ($3='' OR status=$3)
		ORDER BY received_at DESC, event_id DESC LIMIT $4`, tenantID, companyID, strings.TrimSpace(status), limit)
	if err != nil {
		return nil, fmt.Errorf("postgres admin: list scoped events: %w", err)
	}
	defer rows.Close()
	var result []admin.EventSummary
	for rows.Next() {
		var event admin.EventSummary
		if err := rows.Scan(&event.EventID, &event.EventType, &event.Status, &event.CorrelationID, &event.ReceivedAt); err != nil {
			return nil, fmt.Errorf("postgres admin: scan event summary: %w", err)
		}
		result = append(result, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres admin: read event summaries: %w", err)
	}
	return result, nil
}

func (s *AdminStore) GetEvent(ctx context.Context, tenantID string, companyID uuid.UUID, eventID string) (admin.EventSummary, error) {
	if s == nil || s.pool == nil || tenantID == "" || companyID == uuid.Nil || eventID == "" {
		return admin.EventSummary{}, ErrAdminEventNotFound
	}
	var event admin.EventSummary
	err := s.pool.QueryRow(ctx, `
		SELECT event_id, event_type, status, correlation_id, received_at
		FROM inbox_events WHERE event_id=$1 AND tenant_id=$2 AND company_id=$3`, eventID, tenantID, companyID).
		Scan(&event.EventID, &event.EventType, &event.Status, &event.CorrelationID, &event.ReceivedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return admin.EventSummary{}, ErrAdminEventNotFound
	}
	if err != nil {
		return admin.EventSummary{}, fmt.Errorf("postgres admin: load scoped event: %w", err)
	}
	return event, nil
}
