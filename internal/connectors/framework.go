package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrCheckpointConflict  = errors.New("connectors: checkpoint changed concurrently")
	ErrInvalidState        = errors.New("connectors: invalid connector state")
	ErrPullLeaseInProgress = errors.New("connectors: pull lease is already held")
)

type Connector interface {
	Check(context.Context) error
	Pull(context.Context, json.RawMessage) (Batch, json.RawMessage, error)
}

type InboundRecord struct {
	Message        RawInboundMessage
	IdempotencyKey string
}

type Batch struct {
	Records []InboundRecord
}

type CheckpointStore interface {
	Load(context.Context, uuid.UUID) (json.RawMessage, error)
	Save(context.Context, uuid.UUID, json.RawMessage, json.RawMessage) error
}

type PullLeaseStore interface {
	Claim(context.Context, uuid.UUID, string, time.Duration) (bool, error)
	Release(context.Context, uuid.UUID, string) error
}

type AcceptFunc func(context.Context, RawInboundMessage, string) error

type PullRunner struct {
	connector Connector
	store     CheckpointStore
	accept    AcceptFunc
	systemID  uuid.UUID
}

func NewPullRunner(systemID uuid.UUID, connector Connector, store CheckpointStore, accept AcceptFunc) (*PullRunner, error) {
	if systemID == uuid.Nil || connector == nil || store == nil || accept == nil {
		return nil, errors.New("connectors: pull runner requires system, connector, checkpoint store, and inbound acceptor")
	}
	return &PullRunner{systemID: systemID, connector: connector, store: store, accept: accept}, nil
}

func (r *PullRunner) Sync(ctx context.Context) (int, error) {
	if r == nil || r.connector == nil || r.store == nil || r.accept == nil {
		return 0, errors.New("connectors: pull runner is not configured")
	}
	state, err := r.store.Load(ctx, r.systemID)
	if err != nil {
		return 0, fmt.Errorf("connectors: load checkpoint: %w", err)
	}
	if len(state) == 0 {
		state = json.RawMessage(`{}`)
	}
	batch, nextState, err := r.connector.Pull(ctx, append(json.RawMessage(nil), state...))
	if err != nil {
		return 0, fmt.Errorf("connectors: pull batch: %w", err)
	}
	if !isJSONState(nextState) {
		return 0, ErrInvalidState
	}
	for index, record := range batch.Records {
		if strings.TrimSpace(record.Message.SourceSystem) == "" || len(record.Message.Body) == 0 ||
			strings.TrimSpace(record.IdempotencyKey) == "" {
			return index, fmt.Errorf("connectors: batch record %d is incomplete", index)
		}
		if err := r.accept(ctx, record.Message, record.IdempotencyKey); err != nil {
			return index, fmt.Errorf("connectors: accept batch record %d: %w", index, err)
		}
	}
	if err := r.store.Save(ctx, r.systemID, state, nextState); err != nil {
		return len(batch.Records), fmt.Errorf("connectors: save checkpoint: %w", err)
	}
	return len(batch.Records), nil
}

func RunPullSchedule(ctx context.Context, interval time.Duration, runner *PullRunner, onError func(error)) error {
	if interval <= 0 || runner == nil || onError == nil {
		return errors.New("connectors: schedule requires a positive interval, pull runner, and error handler")
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if _, err := runner.Sync(ctx); err != nil {
			onError(err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func isJSONState(state json.RawMessage) bool {
	if !json.Valid(state) {
		return false
	}
	var object map[string]json.RawMessage
	return json.Unmarshal(state, &object) == nil && object != nil
}

type SystemStatus string

const (
	SystemActive    SystemStatus = "ACTIVE"
	SystemSuspended SystemStatus = "SUSPENDED"
)

type ConnectedSystem struct {
	ID               uuid.UUID    `json:"id"`
	TenantID         string       `json:"tenant_id"`
	CompanyID        uuid.UUID    `json:"company_id"`
	SourceSystem     string       `json:"source_system"`
	SystemType       string       `json:"system_type"`
	Status           SystemStatus `json:"status"`
	AllowedLedgerIDs []string     `json:"allowed_ledger_ids"`
	SecretConfigured bool         `json:"secret_configured"`
	SecretGraceUntil *time.Time   `json:"secret_grace_until,omitempty"`
	CreatedAt        time.Time    `json:"created_at"`
	UpdatedAt        time.Time    `json:"updated_at"`
}

func (s ConnectedSystem) Validate() error {
	if s.ID == uuid.Nil || strings.TrimSpace(s.TenantID) == "" || s.CompanyID == uuid.Nil ||
		!connectorNamePattern.MatchString(s.SourceSystem) || strings.TrimSpace(s.SystemType) == "" ||
		(s.Status != SystemActive && s.Status != SystemSuspended) || len(s.AllowedLedgerIDs) == 0 {
		return errors.New("connectors: invalid connected system")
	}
	seen := make(map[string]struct{}, len(s.AllowedLedgerIDs))
	for _, ledgerID := range s.AllowedLedgerIDs {
		if strings.TrimSpace(ledgerID) == "" || strings.TrimSpace(ledgerID) != ledgerID {
			return errors.New("connectors: allowed ledger IDs must be non-empty and trimmed")
		}
		if _, exists := seen[ledgerID]; exists {
			return errors.New("connectors: allowed ledger IDs must be unique")
		}
		seen[ledgerID] = struct{}{}
	}
	return nil
}

type ConnectorRegistry interface {
	Get(string) (Connector, bool)
}

type StaticRegistry map[string]Connector

func (r StaticRegistry) Get(sourceSystem string) (Connector, bool) {
	connector, ok := r[sourceSystem]
	return connector, ok
}

type HTTPStatusError struct {
	StatusCode int
}

func (e HTTPStatusError) Error() string {
	return fmt.Sprintf("connectors: remote endpoint returned HTTP %d", e.StatusCode)
}

func checkHTTPResponse(response *http.Response) error {
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return HTTPStatusError{StatusCode: response.StatusCode}
	}
	return nil
}
