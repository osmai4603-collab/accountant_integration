package admin

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/connectors"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
)

func (s *Service) ListConnectorSystems(ctx context.Context, principal security.ActorPrincipal, correlationID string, companyID uuid.UUID) ([]connectors.ConnectedSystem, error) {
	correlationID = normalizeCorrelationID(correlationID)
	if err := s.requireRole(ctx, principal, correlationID, "CONNECTOR_SYSTEMS_LISTED", "connected_systems", security.RoleConfigAdmin); err != nil {
		return nil, err
	}
	if err := s.requireCompany(ctx, principal, correlationID, "CONNECTOR_SYSTEMS_LISTED", companyID); err != nil {
		return nil, err
	}
	systems, err := s.deps.Connectors.List(ctx, principal.TenantID, companyID)
	if err != nil {
		return nil, serviceErr(ErrUnavailable, "CONNECTOR_SYSTEM_QUERY_FAILED")
	}
	if err := s.audit(ctx, principal, correlationID, companyID, "CONNECTOR_SYSTEMS_LISTED", "company", companyID.String(), "", nil); err != nil {
		return nil, err
	}
	return systems, nil
}

type CreateConnectorSystemRequest struct {
	CompanyID        uuid.UUID
	SourceSystem     string
	SystemType       string
	AllowedLedgerIDs []string
	SecretRef        string
	ConnectorType    string
	Settings         json.RawMessage
	Reason           string
}

func (s *Service) CreateConnectorSystem(ctx context.Context, principal security.ActorPrincipal, correlationID string, req CreateConnectorSystemRequest) (connectors.ConnectedSystem, error) {
	correlationID = normalizeCorrelationID(correlationID)
	if err := s.requireRole(ctx, principal, correlationID, "CONNECTOR_SYSTEM_CREATED", "connected_systems", security.RoleConfigAdmin); err != nil {
		return connectors.ConnectedSystem{}, err
	}
	if err := s.requireCompany(ctx, principal, correlationID, "CONNECTOR_SYSTEM_CREATED", req.CompanyID); err != nil {
		return connectors.ConnectedSystem{}, err
	}
	req.SourceSystem = strings.TrimSpace(req.SourceSystem)
	req.SystemType = strings.TrimSpace(req.SystemType)
	req.SecretRef = strings.TrimSpace(req.SecretRef)
	req.ConnectorType = strings.ToUpper(strings.TrimSpace(req.ConnectorType))
	req.Reason = strings.TrimSpace(req.Reason)
	if req.ConnectorType == "" {
		req.ConnectorType = "WEBHOOK"
	}
	if req.Settings == nil {
		req.Settings = json.RawMessage(`{}`)
	}
	system := connectors.ConnectedSystem{ID: uuid.New(), TenantID: principal.TenantID, CompanyID: req.CompanyID,
		SourceSystem: req.SourceSystem, SystemType: req.SystemType, Status: connectors.SystemActive, AllowedLedgerIDs: req.AllowedLedgerIDs}
	if len(req.Reason) == 0 || len(req.Reason) > 500 || !validSecretRef(req.SecretRef) ||
		(req.ConnectorType != "WEBHOOK" && req.ConnectorType != "REST_PULL" && req.ConnectorType != "BATCH_FILE") ||
		!validConnectorSettings(req.ConnectorType, req.Settings) || system.Validate() != nil {
		return connectors.ConnectedSystem{}, serviceErr(ErrInvalidRequest, "INVALID_CONNECTOR_SYSTEM")
	}
	after, _ := json.Marshal(system)
	if err := s.audit(ctx, principal, correlationID, req.CompanyID, "CONNECTOR_SYSTEM_CREATE_REQUESTED", "connected_system", system.ID.String(),
		req.Reason, map[string]string{"status": "ACTIVE"}, nil, after); err != nil {
		return connectors.ConnectedSystem{}, err
	}
	created, err := s.deps.Connectors.Create(ctx, ConnectorRegistration{System: system, SecretRef: req.SecretRef, ConnectorType: req.ConnectorType, Settings: req.Settings, Reason: req.Reason})
	if err != nil {
		if errors.Is(err, ErrConnectorStateConflict) {
			return connectors.ConnectedSystem{}, serviceErr(ErrConflict, "CONNECTOR_SYSTEM_ALREADY_EXISTS")
		}
		return connectors.ConnectedSystem{}, serviceErr(ErrUnavailable, "CONNECTOR_SYSTEM_CREATE_FAILED")
	}
	createdJSON, _ := json.Marshal(created)
	if err := s.audit(ctx, principal, correlationID, req.CompanyID, "CONNECTOR_SYSTEM_CREATED", "connected_system", created.ID.String(),
		req.Reason, map[string]string{"status": string(created.Status)}, nil, createdJSON); err != nil {
		return connectors.ConnectedSystem{}, err
	}
	return created, nil
}

func (s *Service) RotateConnectorSecret(ctx context.Context, principal security.ActorPrincipal, correlationID string, companyID, id uuid.UUID, newSecretRef, reason string) (connectors.ConnectedSystem, error) {
	correlationID = normalizeCorrelationID(correlationID)
	if err := s.requireRole(ctx, principal, correlationID, "CONNECTOR_SECRET_ROTATED", id.String(), security.RoleConfigAdmin); err != nil {
		return connectors.ConnectedSystem{}, err
	}
	if err := s.requireCompany(ctx, principal, correlationID, "CONNECTOR_SECRET_ROTATED", companyID); err != nil {
		return connectors.ConnectedSystem{}, err
	}
	newSecretRef = strings.TrimSpace(newSecretRef)
	reason = strings.TrimSpace(reason)
	if !validSecretRef(newSecretRef) || len(reason) == 0 || len(reason) > 500 {
		return connectors.ConnectedSystem{}, serviceErr(ErrInvalidRequest, "INVALID_SECRET_ROTATION")
	}
	before, err := s.deps.Connectors.Get(ctx, principal.TenantID, companyID, id)
	if err != nil {
		return connectors.ConnectedSystem{}, serviceErr(ErrNotFound, "CONNECTOR_SYSTEM_NOT_FOUND")
	}
	beforeJSON, _ := json.Marshal(before)
	if err := s.audit(ctx, principal, correlationID, companyID, "CONNECTOR_SECRET_ROTATION_REQUESTED", "connected_system", id.String(), reason, nil, beforeJSON, nil); err != nil {
		return connectors.ConnectedSystem{}, err
	}
	grace := s.deps.ConnectorSecretGrace
	if grace <= 0 {
		grace = 15 * time.Minute
	}
	after, err := s.deps.Connectors.RotateSecret(ctx, principal.TenantID, companyID, id, newSecretRef, time.Now().UTC().Add(grace))
	if err != nil {
		return connectors.ConnectedSystem{}, mapConnectorStoreError(err)
	}
	afterJSON, _ := json.Marshal(after)
	if err := s.audit(ctx, principal, correlationID, companyID, "CONNECTOR_SECRET_ROTATED", "connected_system", id.String(), reason, map[string]string{"status": string(after.Status)}, beforeJSON, afterJSON); err != nil {
		return connectors.ConnectedSystem{}, err
	}
	return after, nil
}

func (s *Service) TransitionConnectorSystem(ctx context.Context, principal security.ActorPrincipal, correlationID string, companyID, id uuid.UUID, status connectors.SystemStatus, reason string) (connectors.ConnectedSystem, error) {
	correlationID = normalizeCorrelationID(correlationID)
	action := "CONNECTOR_SYSTEM_ACTIVATED"
	if status == connectors.SystemSuspended {
		action = "CONNECTOR_SYSTEM_SUSPENDED"
	}
	if err := s.requireRole(ctx, principal, correlationID, action, id.String(), security.RoleConfigAdmin); err != nil {
		return connectors.ConnectedSystem{}, err
	}
	if err := s.requireCompany(ctx, principal, correlationID, action, companyID); err != nil {
		return connectors.ConnectedSystem{}, err
	}
	reason = strings.TrimSpace(reason)
	if len(reason) == 0 || len(reason) > 500 {
		return connectors.ConnectedSystem{}, serviceErr(ErrInvalidRequest, "REASON_REQUIRED")
	}
	before, err := s.deps.Connectors.Get(ctx, principal.TenantID, companyID, id)
	if err != nil {
		return connectors.ConnectedSystem{}, serviceErr(ErrNotFound, "CONNECTOR_SYSTEM_NOT_FOUND")
	}
	beforeJSON, _ := json.Marshal(before)
	if err := s.audit(ctx, principal, correlationID, companyID, action+"_REQUESTED", "connected_system", id.String(), reason, nil, beforeJSON, nil); err != nil {
		return connectors.ConnectedSystem{}, err
	}
	after, err := s.deps.Connectors.SetStatus(ctx, principal.TenantID, companyID, id, status)
	if err != nil {
		return connectors.ConnectedSystem{}, mapConnectorStoreError(err)
	}
	afterJSON, _ := json.Marshal(after)
	if err := s.audit(ctx, principal, correlationID, companyID, action, "connected_system", id.String(), reason, map[string]string{"status": string(status)}, beforeJSON, afterJSON); err != nil {
		return connectors.ConnectedSystem{}, err
	}
	return after, nil
}

func (s *Service) CheckConnectorSystem(ctx context.Context, principal security.ActorPrincipal, correlationID string, companyID, id uuid.UUID) error {
	correlationID = normalizeCorrelationID(correlationID)
	if err := s.requireRole(ctx, principal, correlationID, "CONNECTOR_CHECK_REQUESTED", id.String(), security.RoleConfigAdmin); err != nil {
		return err
	}
	if err := s.requireCompany(ctx, principal, correlationID, "CONNECTOR_CHECK_REQUESTED", companyID); err != nil {
		return err
	}
	if s.deps.ConnectorChecker == nil {
		return serviceErr(ErrUnavailable, "CONNECTOR_CHECK_UNAVAILABLE")
	}
	system, err := s.deps.Connectors.Get(ctx, principal.TenantID, companyID, id)
	if err != nil {
		return serviceErr(ErrNotFound, "CONNECTOR_SYSTEM_NOT_FOUND")
	}
	if err := s.audit(ctx, principal, correlationID, companyID, "CONNECTOR_CHECK_REQUESTED", "connected_system", id.String(), "", nil); err != nil {
		return err
	}
	err = s.deps.ConnectorChecker.CheckSystem(ctx, system)
	action, code := "CONNECTOR_CHECK_SUCCEEDED", "ready"
	if err != nil {
		action, code = "CONNECTOR_CHECK_FAILED", "unavailable"
	}
	if auditErr := s.audit(ctx, principal, correlationID, companyID, action, "connected_system", id.String(), "", map[string]string{"status": code}); auditErr != nil {
		return auditErr
	}
	if err != nil {
		return serviceErr(ErrUnavailable, "CONNECTOR_CHECK_FAILED")
	}
	return nil
}

func mapConnectorStoreError(err error) error {
	switch {
	case errors.Is(err, ErrConnectorSystemNotFound):
		return serviceErr(ErrNotFound, "CONNECTOR_SYSTEM_NOT_FOUND")
	case errors.Is(err, ErrConnectorStateConflict):
		return serviceErr(ErrConflict, "CONNECTOR_STATE_CONFLICT")
	default:
		return serviceErr(ErrUnavailable, "CONNECTOR_OPERATION_FAILED")
	}
}
