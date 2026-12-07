package admin

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/reliability"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
)

type ListEventsRequest struct {
	CompanyID uuid.UUID
	Status    string
	From      time.Time
	To        time.Time
	Cursor    string
	Limit     int
}

func (s *Service) ListEvents(ctx context.Context, principal security.ActorPrincipal, correlationID string, req ListEventsRequest) (eventListResponse, error) {
	correlationID = normalizeCorrelationID(correlationID)
	if err := s.requireRole(ctx, principal, correlationID, "EVENTS_LISTED", "company", security.RoleReadOnlyAudit, security.RoleReplayOperator, security.RoleConfigAdmin); err != nil {
		return eventListResponse{}, err
	}
	if err := s.requireCompany(ctx, principal, correlationID, "EVENTS_LISTED", req.CompanyID); err != nil {
		return eventListResponse{}, err
	}
	query := EventQuery{TenantID: principal.TenantID, CompanyID: req.CompanyID, Status: strings.TrimSpace(req.Status), Limit: NormalizeEventLimit(req.Limit), From: req.From, To: req.To}
	if !req.From.IsZero() && !req.To.IsZero() && !req.From.Before(req.To) {
		return eventListResponse{}, serviceErr(ErrInvalidRequest, "INVALID_TIME_RANGE")
	}
	if strings.TrimSpace(req.Cursor) != "" {
		cursor, err := DecodeSignedEventCursor(s.cursorSecret, principal.TenantID, req.CompanyID, req.Cursor)
		if err != nil {
			return eventListResponse{}, serviceErr(ErrInvalidRequest, "INVALID_CURSOR")
		}
		query.Cursor = &cursor
	}
	if err := s.audit(ctx, principal, correlationID, req.CompanyID, "EVENTS_LISTED", "company", req.CompanyID.String(), "", map[string]string{"status": query.Status}); err != nil {
		return eventListResponse{}, err
	}
	page, err := s.deps.Events.ListEvents(ctx, query)
	if err != nil {
		return eventListResponse{}, serviceErr(ErrUnavailable, "ADMIN_QUERY_FAILED")
	}
	response := eventListResponse{Events: page.Events}
	if page.NextCursor != nil {
		response.NextCursor = EncodeSignedEventCursor(s.cursorSecret, principal.TenantID, req.CompanyID, *page.NextCursor)
	}
	return response, nil
}

type ReplayEventRequest struct {
	CompanyID uuid.UUID
	EventID   string
	Reason    string
}

func (s *Service) ReplayEvent(ctx context.Context, principal security.ActorPrincipal, correlationID string, req ReplayEventRequest) error {
	correlationID = normalizeCorrelationID(correlationID)
	eventID := strings.TrimSpace(req.EventID)
	if err := s.requireRole(ctx, principal, correlationID, "EVENT_REPLAY_REQUESTED", eventID, security.RoleReplayOperator); err != nil {
		return err
	}
	if err := s.requireCompany(ctx, principal, correlationID, "EVENT_REPLAY_REQUESTED", req.CompanyID); err != nil {
		return err
	}
	if strings.TrimSpace(req.Reason) == "" {
		return serviceErr(ErrInvalidRequest, "REASON_REQUIRED")
	}
	event, err := s.deps.Events.GetEvent(ctx, principal.TenantID, req.CompanyID, eventID)
	if err != nil {
		return serviceErr(ErrNotFound, "EVENT_NOT_FOUND")
	}
	before, _ := json.Marshal(map[string]string{"status": event.Status})
	if err := s.audit(ctx, principal, correlationID, req.CompanyID, "EVENT_REPLAY_REQUESTED", "event", eventID,
		req.Reason, map[string]string{"event_id": eventID, "status": event.Status}, before, nil); err != nil {
		return err
	}
	if err := s.deps.Replay.Replay(ctx, principal.TenantID, req.CompanyID, eventID); err != nil {
		switch {
		case errors.Is(err, reliability.ErrReplayTargetNotFound):
			return serviceErr(ErrNotFound, "EVENT_NOT_FOUND")
		case errors.Is(err, reliability.ErrReplayNotAllowed), errors.Is(err, reliability.ErrReplayInProgress), errors.Is(err, reliability.ErrReplayUnknownStatus):
			return serviceErr(ErrConflict, "REPLAY_NOT_AVAILABLE")
		default:
			return serviceErr(ErrUnavailable, "REPLAY_FAILED")
		}
	}
	return nil
}

type BypassConvoyRequest struct {
	CompanyID uuid.UUID
	EventID   string
	Reason    string
}

func (s *Service) BypassConvoyBlock(ctx context.Context, principal security.ActorPrincipal, correlationID string, req BypassConvoyRequest) error {
	correlationID = normalizeCorrelationID(correlationID)
	eventID := strings.TrimSpace(req.EventID)
	if err := s.requireRole(ctx, principal, correlationID, "CONVOY_BLOCK_BYPASS_REQUESTED", eventID, security.RoleReplayOperator); err != nil {
		return err
	}
	if err := s.requireCompany(ctx, principal, correlationID, "CONVOY_BLOCK_BYPASS_REQUESTED", req.CompanyID); err != nil {
		return err
	}
	if strings.TrimSpace(req.Reason) == "" {
		return serviceErr(ErrInvalidRequest, "REASON_REQUIRED")
	}
	if s.deps.Convoy == nil {
		return serviceErr(ErrUnavailable, "CONVOY_BYPASS_UNAVAILABLE")
	}
	event, err := s.deps.Events.GetEvent(ctx, principal.TenantID, req.CompanyID, eventID)
	if err != nil {
		return serviceErr(ErrNotFound, "EVENT_NOT_FOUND")
	}
	if event.Status != "TERMINAL_FAILED" && event.Status != "ENGINE_REJECTED" {
		return serviceErr(ErrConflict, "CONVOY_BYPASS_NOT_ALLOWED")
	}
	before, _ := json.Marshal(map[string]string{"status": event.Status})
	if err := s.audit(ctx, principal, correlationID, req.CompanyID, "CONVOY_BLOCK_BYPASS_REQUESTED", "event", eventID,
		req.Reason, map[string]string{"event_id": eventID, "status": event.Status, "result": "requested"}, before, nil); err != nil {
		return err
	}
	if err := s.deps.Convoy.BypassConvoyBlock(ctx, principal.TenantID, req.CompanyID, eventID, req.Reason); err != nil {
		return serviceErr(ErrUnavailable, "CONVOY_BYPASS_FAILED")
	}
	return nil
}
