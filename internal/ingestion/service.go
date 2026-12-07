package ingestion

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/tracecontext"
)

var (
	ErrInvalidInbound       = errors.New("ingestion: invalid inbound event")
	ErrIdempotencyConflict  = errors.New("ingestion: idempotency key reused with a different payload")
	ErrInboundNotConfigured = errors.New("ingestion: inbound port is not configured")
)

const maxOrderingKeyLength = 256

// InboundMessage is the stable input contract of the ingestion boundary. It is
// built by application adapters after source authentication/verification; it
// intentionally carries no connector-specific signature or timestamp fields.
type InboundMessage struct {
	SourceSystem string
	Body         []byte
	Traceparent  string
	ReceivedAt   time.Time
}

type InboundPort interface {
	Accept(ctx context.Context, message InboundMessage, idempotencyHeader string) (AcceptResult, error)
}

type InboxStore interface {
	Save(ctx context.Context, event InboxEvent) (SaveResult, error)
}

type InboxEvent struct {
	Envelope      contracts.EventEnvelope
	RawPayload    []byte
	PayloadDigest string
	OrderingKey   string
}

type SaveResult struct {
	EventID       string
	CorrelationID string
	Duplicate     bool
}

type AcceptResult struct {
	EventID       string
	CorrelationID string
	Duplicate     bool
}

type Service struct {
	store InboxStore
	now   func() time.Time
}

func NewService(store InboxStore) (*Service, error) {
	if store == nil {
		return nil, errors.New("ingestion: inbox store is required")
	}
	return &Service{store: store, now: time.Now}, nil
}

type inboundWireEvent struct {
	EventType      string          `json:"event_type"`
	SchemaVersion  string          `json:"schema_version"`
	TenantID       string          `json:"tenant_id"`
	CompanyID      string          `json:"company_id"`
	LedgerID       string          `json:"ledger_id"`
	SourceEventID  string          `json:"source_event_id"`
	IdempotencyKey string          `json:"idempotency_key"`
	OccurredAt     time.Time       `json:"occurred_at"`
	EffectiveAt    time.Time       `json:"effective_at"`
	OrderingKey    string          `json:"ordering_key,omitempty"`
	Payload        json.RawMessage `json:"payload"`
}

func (s *Service) Accept(ctx context.Context, message InboundMessage, idempotencyHeader string) (AcceptResult, error) {
	if s == nil || s.store == nil {
		return AcceptResult{}, ErrInboundNotConfigured
	}
	if strings.TrimSpace(message.SourceSystem) == "" || len(message.Body) == 0 || !json.Valid(message.Body) {
		return AcceptResult{}, ErrInvalidInbound
	}
	var wire inboundWireEvent
	if err := json.Unmarshal(message.Body, &wire); err != nil {
		return AcceptResult{}, fmt.Errorf("%w: %v", ErrInvalidInbound, err)
	}
	wire.IdempotencyKey = strings.TrimSpace(wire.IdempotencyKey)
	wire.OrderingKey = strings.TrimSpace(wire.OrderingKey)
	idempotencyHeader = strings.TrimSpace(idempotencyHeader)
	if wire.IdempotencyKey != "" && idempotencyHeader != "" && wire.IdempotencyKey != idempotencyHeader {
		return AcceptResult{}, fmt.Errorf("%w: header and body idempotency keys differ", ErrInvalidInbound)
	}
	if wire.IdempotencyKey == "" {
		wire.IdempotencyKey = idempotencyHeader
	}
	companyID, companyErr := uuid.Parse(wire.CompanyID)
	if wire.EventType == "" || wire.SchemaVersion == "" || wire.TenantID == "" || companyErr != nil ||
		wire.SourceEventID == "" || wire.IdempotencyKey == "" || wire.OccurredAt.IsZero() ||
		wire.EffectiveAt.IsZero() || !isJSONObject(wire.Payload) {
		return AcceptResult{}, ErrInvalidInbound
	}
	if len(wire.OrderingKey) > maxOrderingKeyLength {
		return AcceptResult{}, fmt.Errorf("%w: ordering_key exceeds %d characters", ErrInvalidInbound, maxOrderingKeyLength)
	}

	receivedAt := message.ReceivedAt
	if receivedAt.IsZero() {
		receivedAt = s.now().UTC()
	}
	correlationID := uuid.NewString()
	envelope := contracts.EventEnvelope{
		EventID:        uuid.NewString(),
		EventType:      wire.EventType,
		SchemaVersion:  wire.SchemaVersion,
		TenantID:       strings.TrimSpace(wire.TenantID),
		CompanyID:      companyID.String(),
		LedgerID:       strings.TrimSpace(wire.LedgerID),
		SourceSystem:   strings.TrimSpace(message.SourceSystem),
		SourceEventID:  strings.TrimSpace(wire.SourceEventID),
		CorrelationID:  correlationID,
		IdempotencyKey: wire.IdempotencyKey,
		OccurredAt:     wire.OccurredAt.UTC(),
		EffectiveAt:    wire.EffectiveAt.UTC(),
		ReceivedAt:     receivedAt.UTC(),
		Payload:        append(json.RawMessage(nil), wire.Payload...),
	}
	if tracecontext.Valid(message.Traceparent) {
		envelope.Metadata = map[string]string{"traceparent": message.Traceparent}
	}
	digest := sha256.Sum256(message.Body)
	saved, err := s.store.Save(ctx, InboxEvent{
		Envelope:      envelope,
		RawPayload:    append([]byte(nil), message.Body...),
		PayloadDigest: hex.EncodeToString(digest[:]),
		OrderingKey:   wire.OrderingKey,
	})
	if err != nil {
		return AcceptResult{}, err
	}
	return AcceptResult{
		EventID:       saved.EventID,
		CorrelationID: saved.CorrelationID,
		Duplicate:     saved.Duplicate,
	}, nil
}

func isJSONObject(raw json.RawMessage) bool {
	var object map[string]json.RawMessage
	return len(raw) > 0 && json.Unmarshal(raw, &object) == nil && object != nil
}
