package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/reliability"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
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

type eventListResponse struct {
	Events     []EventSummary `json:"events"`
	NextCursor string         `json:"next_cursor,omitempty"`
}

func (h *Handler) listEvents(w http.ResponseWriter, r *http.Request) {
	principal, ok := principal(w, r)
	if !ok {
		return
	}
	if err := h.authorizer.Require(principal, security.RoleReadOnlyAudit, security.RoleReplayOperator, security.RoleConfigAdmin); err != nil {
		if !h.auditDenied(w, r, principal, "EVENTS_LISTED", "company") {
			return
		}
		allowed(w, err)
		return
	}
	companyID, ok := h.companyScope(w, r, principal, "EVENTS_LISTED")
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	query := EventQuery{
		TenantID:  principal.TenantID,
		CompanyID: companyID,
		Status:    strings.TrimSpace(r.URL.Query().Get("status")),
		Limit:     NormalizeEventLimit(limit),
	}
	from, err := parseEventTime(r.URL.Query().Get("from"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_TIME_RANGE")
		return
	}
	to, err := parseEventTime(r.URL.Query().Get("to"))
	if err != nil || (!from.IsZero() && !to.IsZero() && !from.Before(to)) {
		writeError(w, http.StatusBadRequest, "INVALID_TIME_RANGE")
		return
	}
	query.From, query.To = from, to
	if rawCursor := strings.TrimSpace(r.URL.Query().Get("cursor")); rawCursor != "" {
		cursor, err := h.decodeSignedEventCursor(principal.TenantID, companyID, rawCursor)
		if err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_CURSOR")
			return
		}
		query.Cursor = &cursor
	}
	if !audit(w, r, h.deps.Audit, principal, companyID, "EVENTS_LISTED", "company", companyID.String(), "", map[string]string{"status": query.Status}) {
		return
	}
	page, err := h.deps.Events.ListEvents(r.Context(), query)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "ADMIN_QUERY_FAILED")
		return
	}
	response := eventListResponse{Events: page.Events}
	if page.NextCursor != nil {
		response.NextCursor = h.encodeSignedEventCursor(principal.TenantID, companyID, *page.NextCursor)
	}
	writeJSON(w, http.StatusOK, response)
}

func parseEventTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, err
	}
	return parsed.UTC(), nil
}

func (h *Handler) replay(w http.ResponseWriter, r *http.Request) {
	principal, ok := principal(w, r)
	if !ok {
		return
	}
	if err := h.authorizer.Require(principal, security.RoleReplayOperator); err != nil {
		if !h.auditDenied(w, r, principal, "EVENT_REPLAY_REQUESTED", r.PathValue("id")) {
			return
		}
		allowed(w, err)
		return
	}
	companyID, ok := h.companyScope(w, r, principal, "EVENT_REPLAY_REQUESTED")
	if !ok {
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if !decode(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Reason) == "" {
		writeError(w, http.StatusBadRequest, "REASON_REQUIRED")
		return
	}
	eventID := strings.TrimSpace(r.PathValue("id"))
	event, err := h.deps.Events.GetEvent(r.Context(), principal.TenantID, companyID, eventID)
	if err != nil {
		writeError(w, http.StatusNotFound, "EVENT_NOT_FOUND")
		return
	}
	before, _ := json.Marshal(map[string]string{"status": event.Status})
	if !audit(w, r, h.deps.Audit, principal, companyID, "EVENT_REPLAY_REQUESTED", "event", eventID,
		body.Reason, map[string]string{"event_id": eventID, "status": event.Status}, before, nil) {
		return
	}
	if err := h.deps.Replay.Replay(r.Context(), principal.TenantID, companyID, eventID); err != nil {
		switch {
		case errors.Is(err, reliability.ErrReplayTargetNotFound):
			writeError(w, http.StatusNotFound, "EVENT_NOT_FOUND")
		case errors.Is(err, reliability.ErrReplayNotAllowed), errors.Is(err, reliability.ErrReplayInProgress), errors.Is(err, reliability.ErrReplayUnknownStatus):
			writeError(w, http.StatusConflict, "REPLAY_NOT_AVAILABLE")
		default:
			writeError(w, http.StatusServiceUnavailable, "REPLAY_FAILED")
		}
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"event_id": eventID, "status": "replay_accepted"})
}
