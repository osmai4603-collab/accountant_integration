package ingestion

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
)

var ErrStatusNotFound = errors.New("ingestion: event status not found")

type StatusQuery struct {
	TenantID     string
	CompanyID    uuid.UUID
	SourceSystem string
	EventID      string
}

func (q StatusQuery) Validate() error {
	if strings.TrimSpace(q.TenantID) == "" || q.CompanyID == uuid.Nil ||
		strings.TrimSpace(q.SourceSystem) == "" || strings.TrimSpace(q.EventID) == "" {
		return ErrInvalidInbound
	}
	return nil
}

type StatusResult struct {
	EventID       string                `json:"event_id"`
	Status        contracts.EventStatus `json:"status"`
	CorrelationID string                `json:"correlation_id"`
	PostedEntryID string                `json:"posted_entry_id,omitempty"`
}

type StatusStore interface {
	LookupStatus(context.Context, StatusQuery) (StatusResult, error)
}

type StatusService struct {
	store StatusStore
}

func NewStatusService(store StatusStore) (*StatusService, error) {
	if store == nil {
		return nil, errors.New("ingestion: status store is required")
	}
	return &StatusService{store: store}, nil
}

func (s *StatusService) Lookup(ctx context.Context, query StatusQuery) (StatusResult, error) {
	if s == nil || s.store == nil {
		return StatusResult{}, ErrInboundNotConfigured
	}
	if err := query.Validate(); err != nil {
		return StatusResult{}, err
	}
	result, err := s.store.LookupStatus(ctx, StatusQuery{
		TenantID:     strings.TrimSpace(query.TenantID),
		CompanyID:    query.CompanyID,
		SourceSystem: strings.TrimSpace(query.SourceSystem),
		EventID:      strings.TrimSpace(query.EventID),
	})
	if err != nil {
		return StatusResult{}, err
	}
	// Defensive: never expose an accepted/submitted state as posted.
	// posted_entry_id is only meaningful when the event is POSTED.
	if result.Status != contracts.StatusPosted {
		result.PostedEntryID = ""
	}
	if result.EventID == "" || result.Status == "" || result.CorrelationID == "" {
		return StatusResult{}, ErrStatusNotFound
	}
	return result, nil
}
