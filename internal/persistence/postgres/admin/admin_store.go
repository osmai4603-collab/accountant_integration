package admin

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	admin "github.com/osmai4603-collab/accountant_integration/internal/admin/port"
)

var ErrAdminEventNotFound = errors.New("postgres admin: scoped event not found")

type AdminStore struct{ pool *pgxpool.Pool }

func NewAdminStore(pool *pgxpool.Pool) (*AdminStore, error) {
	if pool == nil {
		return nil, errors.New("postgres admin: pool is required")
	}
	return &AdminStore{pool: pool}, nil
}

func (s *AdminStore) ListEvents(ctx context.Context, query admin.EventQuery) (admin.EventPage, error) {
	if s == nil || s.pool == nil || query.TenantID == "" || query.CompanyID == uuid.Nil {
		return admin.EventPage{}, errors.New("postgres admin: scoped event query requires tenant and company")
	}
	limit := admin.NormalizeEventLimit(query.Limit)
	var from, to any
	if !query.From.IsZero() {
		from = query.From
	}
	if !query.To.IsZero() {
		to = query.To
	}
	var cursorAt, cursorID any
	if query.Cursor != nil {
		if query.Cursor.ReceivedAt.IsZero() || strings.TrimSpace(query.Cursor.EventID) == "" {
			return admin.EventPage{}, errors.New("postgres admin: event cursor is incomplete")
		}
		cursorAt = query.Cursor.ReceivedAt
		cursorID = query.Cursor.EventID
	}
	rows, err := s.pool.Query(ctx, `
		SELECT event_id, event_type, status, correlation_id, received_at
		FROM inbox_events
		WHERE tenant_id=$1 AND company_id=$2
		  AND ($3='' OR status=$3)
		  AND ($4::timestamptz IS NULL OR received_at >= $4)
		  AND ($5::timestamptz IS NULL OR received_at < $5)
		  AND ($6::timestamptz IS NULL OR (received_at, event_id) < ($6::timestamptz, $7::text))
		ORDER BY received_at DESC, event_id DESC
		LIMIT $8`,
		query.TenantID, query.CompanyID, strings.TrimSpace(query.Status), from, to, cursorAt, cursorID, limit+1)
	if err != nil {
		return admin.EventPage{}, fmt.Errorf("postgres admin: list scoped events: %w", err)
	}
	defer rows.Close()
	var result []admin.EventSummary
	for rows.Next() {
		var event admin.EventSummary
		if err := rows.Scan(&event.EventID, &event.EventType, &event.Status, &event.CorrelationID, &event.ReceivedAt); err != nil {
			return admin.EventPage{}, fmt.Errorf("postgres admin: scan event summary: %w", err)
		}
		result = append(result, event)
	}
	if err := rows.Err(); err != nil {
		return admin.EventPage{}, fmt.Errorf("postgres admin: read event summaries: %w", err)
	}
	page := admin.EventPage{Events: result}
	if len(result) > limit {
		page.Events = result[:limit]
		last := page.Events[len(page.Events)-1]
		page.NextCursor = &admin.EventCursor{ReceivedAt: last.ReceivedAt, EventID: last.EventID}
	}
	return page, nil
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

func (s *AdminStore) BypassConvoyBlock(ctx context.Context, tenantID string, companyID uuid.UUID, eventID string, reason string) error {
	if s == nil || s.pool == nil || tenantID == "" || companyID == uuid.Nil || strings.TrimSpace(eventID) == "" {
		return errors.New("postgres admin: scoped convoy bypass requires tenant, company, and event")
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return errors.New("postgres admin: convoy bypass reason is required")
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE inbox_events
		SET convoy_bypassed_at = NOW(),
		    convoy_bypass_reason = $4,
		    version = version + 1,
		    updated_at = NOW()
		WHERE event_id = $1 AND tenant_id = $2 AND company_id = $3
		  AND status IN ('TERMINAL_FAILED', 'ENGINE_REJECTED')
		  AND convoy_bypassed_at IS NULL`,
		eventID, tenantID, companyID, reason)
	if err != nil {
		return fmt.Errorf("postgres admin: bypass convoy block: %w", err)
	}
	if tag.RowsAffected() == 1 {
		return nil
	}
	// Idempotent/no-op if already bypassed; otherwise report not found/conflict context.
	var status string
	var bypassedAt *string
	err = s.pool.QueryRow(ctx, `
		SELECT status, convoy_bypassed_at::text
		FROM inbox_events WHERE event_id=$1 AND tenant_id=$2 AND company_id=$3`,
		eventID, tenantID, companyID).Scan(&status, &bypassedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrAdminEventNotFound
	}
	if err != nil {
		return fmt.Errorf("postgres admin: load convoy bypass target: %w", err)
	}
	if bypassedAt != nil && *bypassedAt != "" {
		return nil // idempotent
	}
	return fmt.Errorf("postgres admin: convoy bypass not allowed for status %s", status)
}
