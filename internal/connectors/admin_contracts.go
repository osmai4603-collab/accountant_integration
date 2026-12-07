package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

type ConnectorRegistration struct {
	System        ConnectedSystem
	SecretRef     string
	ConnectorType string
	Settings      json.RawMessage
	Reason        string
}

type ConnectorAdminStore interface {
	List(context.Context, string, uuid.UUID) ([]ConnectedSystem, error)
	Get(context.Context, string, uuid.UUID, uuid.UUID) (ConnectedSystem, error)
	Create(context.Context, ConnectorRegistration) (ConnectedSystem, error)
	RotateSecret(context.Context, string, uuid.UUID, uuid.UUID, string, time.Time) (ConnectedSystem, error)
	SetStatus(context.Context, string, uuid.UUID, uuid.UUID, SystemStatus) (ConnectedSystem, error)
}

type ConnectorSystemChecker interface {
	CheckSystem(context.Context, ConnectedSystem) error
}

var (
	ErrConnectorSystemNotFound = errors.New("connectors: connected system not found")
	ErrConnectorStateConflict  = errors.New("connectors: connected system state conflict")
)
