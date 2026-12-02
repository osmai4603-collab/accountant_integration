package contracts

import (
	"encoding/json"
	"time"
)

// EventStatus represents the lifecycle state of an inbound event inside
// accountant-integration (§7.2). ACCEPTED/SUBMITTED must never be exposed
// as POSTED without a confirmed engine result.
type EventStatus string

const (
	StatusReceived               EventStatus = "RECEIVED"
	StatusAccepted               EventStatus = "ACCEPTED"
	StatusRejected               EventStatus = "REJECTED"
	StatusQueued                 EventStatus = "QUEUED"
	StatusProcessing             EventStatus = "PROCESSING"
	StatusSubmitted              EventStatus = "SUBMITTED"
	StatusPosted                 EventStatus = "POSTED"
	StatusRetryWait              EventStatus = "RETRY_WAIT"
	StatusTerminalFailed         EventStatus = "TERMINAL_FAILED"
	StatusEngineRejected         EventStatus = "ENGINE_REJECTED"
	StatusReconciliationRequired EventStatus = "RECONCILIATION_REQUIRED"
)

// EventEnvelope describes event identity, source context, timestamps, and
// schema version without carrying internal accounting rules (§6.1).
type EventEnvelope struct {
	EventID       string `json:"event_id"`
	EventType     string `json:"event_type"`
	SchemaVersion string `json:"schema_version"`

	TenantID  string `json:"tenant_id"`
	CompanyID string `json:"company_id"`
	LedgerID  string `json:"ledger_id"`

	SourceSystem  string `json:"source_system"`
	SourceEventID string `json:"source_event_id"`

	CorrelationID  string `json:"correlation_id"`
	IdempotencyKey string `json:"idempotency_key"`

	OccurredAt  time.Time `json:"occurred_at"`
	EffectiveAt time.Time `json:"effective_at"`
	ReceivedAt  time.Time `json:"received_at"`

	Payload  json.RawMessage   `json:"payload"`
	Metadata map[string]string `json:"metadata,omitempty"`
}
