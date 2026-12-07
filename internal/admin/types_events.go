package admin

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type EventSummary struct {
	EventID       string    `json:"event_id"`
	EventType     string    `json:"event_type"`
	Status        string    `json:"status"`
	CorrelationID string    `json:"correlation_id"`
	ReceivedAt    time.Time `json:"received_at"`
}

// EventQuery describes a tenant/company-scoped event listing request. Zero
// From/To values mean the bound is unbounded; a nil Cursor requests the first
// page.
type EventQuery struct {
	TenantID  string
	CompanyID uuid.UUID
	Status    string
	From      time.Time
	To        time.Time
	Cursor    *EventCursor
	Limit     int
}

// EventPage is one page of event summaries plus the cursor needed to request
// the following page. NextCursor is nil when this is the last page.
type EventPage struct {
	Events     []EventSummary
	NextCursor *EventCursor
}

type EventStore interface {
	ListEvents(context.Context, EventQuery) (EventPage, error)
	GetEvent(context.Context, string, uuid.UUID, string) (EventSummary, error)
}

type ReplayRunner interface {
	Replay(context.Context, string, uuid.UUID, string) error
}

// ConvoyUnblocker performs a controlled, audited bypass of a convoy head event
// so later events in the same ordering_key can proceed. It must only affect
// events in TERMINAL_FAILED or ENGINE_REJECTED status and must be idempotent.
type ConvoyUnblocker interface {
	BypassConvoyBlock(ctx context.Context, tenantID string, companyID uuid.UUID, eventID string, reason string) error
}

type eventListResponse struct {
	Events     []EventSummary `json:"events"`
	NextCursor string         `json:"next_cursor,omitempty"`
}
