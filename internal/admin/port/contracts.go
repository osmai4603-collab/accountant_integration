package port

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

type UFISKind string

const (
	UFISRule    UFISKind = "RULE"
	UFISMapping UFISKind = "MAPPING"
)

type UFISScope struct {
	Type      string     `json:"scope_type"`
	TenantID  string     `json:"tenant_id,omitempty"`
	CompanyID *uuid.UUID `json:"company_id,omitempty"`
}

type FinancialRuleDefinition struct {
	RuleID               string          `json:"rule_id"`
	Version              string          `json:"version"`
	NameAr               string          `json:"name_ar"`
	Description          string          `json:"description"`
	EventCode            string          `json:"event_code"`
	EligibilityPredicate json.RawMessage `json:"eligibility_predicate"`
	RecognitionBasis     string          `json:"recognition_basis"`
	MeasurementBasis     string          `json:"measurement_basis"`
	ReasonCode           string          `json:"reason_code"`
	Outcome              string          `json:"outcome"`
	ReversalPolicy       string          `json:"reversal_policy"`
	Scope                UFISScope       `json:"scope"`
	KnowledgeReleaseID   *uuid.UUID      `json:"knowledge_release_id,omitempty"`
	EffectiveFrom        time.Time       `json:"effective_from"`
	EffectiveTo          *time.Time      `json:"effective_to,omitempty"`
}

type AccountingMappingDefinition struct {
	MappingID          string          `json:"mapping_id"`
	Version            string          `json:"version"`
	FinancialEventCode string          `json:"financial_event_code"`
	NameAr             string          `json:"name_ar"`
	Description        string          `json:"description"`
	JournalTemplate    json.RawMessage `json:"journal_template"`
	FunctionalCurrency string          `json:"functional_currency"`
	ExchangeRateSource string          `json:"exchange_rate_source,omitempty"`
	Scope              UFISScope       `json:"scope"`
	KnowledgeReleaseID *uuid.UUID      `json:"knowledge_release_id,omitempty"`
	EffectiveFrom      time.Time       `json:"effective_from"`
	EffectiveTo        *time.Time      `json:"effective_to,omitempty"`
}

type UFISVersion struct {
	Kind         UFISKind        `json:"kind"`
	ID           uuid.UUID       `json:"id"`
	Status       string          `json:"status"`
	CreatedBy    string          `json:"created_by"`
	CreatedRole  string          `json:"created_role"`
	ApprovedBy   string          `json:"approved_by,omitempty"`
	ApprovedRole string          `json:"approved_role,omitempty"`
	Reason       string          `json:"reason"`
	Supersedes   *uuid.UUID      `json:"supersedes_id,omitempty"`
	RetiredAt    *time.Time      `json:"retired_at,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
	Definition   json.RawMessage `json:"definition"`
}

type UFISAdminStore interface {
	CreateDraft(context.Context, UFISKind, json.RawMessage, string, string, string, *uuid.UUID) (UFISVersion, error)
	ListVersions(context.Context, string, []uuid.UUID, UFISKind) ([]UFISVersion, error)
	GetVersion(context.Context, string, []uuid.UUID, UFISKind, uuid.UUID) (UFISVersion, error)
	Transition(context.Context, string, []uuid.UUID, UFISKind, uuid.UUID, string, string, string, string) (UFISVersion, error)
}

func ValidUFISKind(kind UFISKind) bool {
	return kind == UFISRule || kind == UFISMapping
}

func ValidateUFISKind(kind UFISKind) bool {
	return ValidUFISKind(kind)
}

var (
	ErrInvalidUFISDefinition = errors.New("admin: invalid UFIS definition")
	ErrUFISVersionNotFound   = errors.New("admin: UFIS version not found")
	ErrUFISStateConflict     = errors.New("admin: UFIS lifecycle state conflict")
)

type EventSummary struct {
	EventID       string    `json:"event_id"`
	EventType     string    `json:"event_type"`
	Status        string    `json:"status"`
	CorrelationID string    `json:"correlation_id"`
	ReceivedAt    time.Time `json:"received_at"`
}

type EventCursor struct {
	ReceivedAt time.Time
	EventID    string
}

const (
	DefaultEventPageLimit = 50
	MaxEventPageLimit     = 100
)

func NormalizeEventLimit(limit int) int {
	if limit < 1 || limit > MaxEventPageLimit {
		return DefaultEventPageLimit
	}
	return limit
}

type EventQuery struct {
	TenantID  string
	CompanyID uuid.UUID
	Status    string
	From      time.Time
	To        time.Time
	Cursor    *EventCursor
	Limit     int
}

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

type ConvoyUnblocker interface {
	BypassConvoyBlock(ctx context.Context, tenantID string, companyID uuid.UUID, eventID string, reason string) error
}
