package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/connectors"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
)

type ConnectorRegistration struct {
	System        connectors.ConnectedSystem
	SecretRef     string
	ConnectorType string
	Settings      json.RawMessage
	Reason        string
}

type ConnectorAdminStore interface {
	List(context.Context, string, uuid.UUID) ([]connectors.ConnectedSystem, error)
	Get(context.Context, string, uuid.UUID, uuid.UUID) (connectors.ConnectedSystem, error)
	Create(context.Context, ConnectorRegistration) (connectors.ConnectedSystem, error)
	RotateSecret(context.Context, string, uuid.UUID, uuid.UUID, string, time.Time) (connectors.ConnectedSystem, error)
	SetStatus(context.Context, string, uuid.UUID, uuid.UUID, connectors.SystemStatus) (connectors.ConnectedSystem, error)
}

type ConnectorSystemChecker interface {
	CheckSystem(context.Context, connectors.ConnectedSystem) error
}

var (
	ErrConnectorSystemNotFound = errors.New("admin: connected system not found")
	ErrConnectorStateConflict  = errors.New("admin: connected system state conflict")
)

func registerConnectorAdminRoutes(mux *http.ServeMux, verifier *security.Verifier, handler *Handler) {
	mux.Handle("GET /admin/v1/connectors/systems", verifier.Middleware(http.HandlerFunc(handler.listConnectorSystems)))
	mux.Handle("POST /admin/v1/connectors/systems", verifier.Middleware(http.HandlerFunc(handler.createConnectorSystem)))
	mux.Handle("POST /admin/v1/connectors/systems/{id}/rotate-secret", verifier.Middleware(http.HandlerFunc(handler.rotateConnectorSecret)))
	mux.Handle("POST /admin/v1/connectors/systems/{id}/suspend", verifier.Middleware(http.HandlerFunc(handler.suspendConnectorSystem)))
	mux.Handle("POST /admin/v1/connectors/systems/{id}/activate", verifier.Middleware(http.HandlerFunc(handler.activateConnectorSystem)))
	mux.Handle("POST /admin/v1/connectors/systems/{id}/check", verifier.Middleware(http.HandlerFunc(handler.checkConnectorSystem)))
}

func (h *Handler) listConnectorSystems(w http.ResponseWriter, r *http.Request) {
	principal, ok := principal(w, r)
	if !ok {
		return
	}
	if err := h.authorizer.Require(principal, security.RoleConfigAdmin); err != nil {
		if h.auditDenied(w, r, principal, "CONNECTOR_SYSTEMS_LISTED", "connected_systems") {
			allowed(w, err)
		}
		return
	}
	companyID, ok := connectorCompanyScope(w, r, h, principal, "CONNECTOR_SYSTEMS_LISTED")
	if !ok {
		return
	}
	systems, err := h.deps.Connectors.List(r.Context(), principal.TenantID, companyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "CONNECTOR_SYSTEM_QUERY_FAILED")
		return
	}
	if !audit(w, r, h.deps.Audit, principal, companyID, "CONNECTOR_SYSTEMS_LISTED", "company", companyID.String(), "", nil) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"systems": systems})
}

func (h *Handler) createConnectorSystem(w http.ResponseWriter, r *http.Request) {
	principal, ok := principal(w, r)
	if !ok {
		return
	}
	if err := h.authorizer.Require(principal, security.RoleConfigAdmin); err != nil {
		if h.auditDenied(w, r, principal, "CONNECTOR_SYSTEM_CREATED", "connected_systems") {
			allowed(w, err)
		}
		return
	}
	var body struct {
		CompanyID        uuid.UUID       `json:"company_id"`
		SourceSystem     string          `json:"source_system"`
		SystemType       string          `json:"system_type"`
		AllowedLedgerIDs []string        `json:"allowed_ledger_ids"`
		SecretRef        string          `json:"secret_ref"`
		ConnectorType    string          `json:"connector_type"`
		Settings         json.RawMessage `json:"settings"`
		Reason           string          `json:"reason"`
	}
	if !decode(w, r, &body) {
		return
	}
	if err := h.tenant.RequireCompany(principal, principal.TenantID, body.CompanyID); err != nil {
		if h.auditDenied(w, r, principal, "CONNECTOR_SYSTEM_CREATED", body.CompanyID.String()) {
			writeError(w, http.StatusForbidden, "FORBIDDEN")
		}
		return
	}
	body.SourceSystem = strings.TrimSpace(body.SourceSystem)
	body.SystemType = strings.TrimSpace(body.SystemType)
	body.SecretRef = strings.TrimSpace(body.SecretRef)
	body.ConnectorType = strings.ToUpper(strings.TrimSpace(body.ConnectorType))
	body.Reason = strings.TrimSpace(body.Reason)
	if body.ConnectorType == "" {
		body.ConnectorType = "WEBHOOK"
	}
	if body.Settings == nil {
		body.Settings = json.RawMessage(`{}`)
	}
	system := connectors.ConnectedSystem{
		ID: uuid.New(), TenantID: principal.TenantID, CompanyID: body.CompanyID,
		SourceSystem: body.SourceSystem, SystemType: body.SystemType,
		Status: connectors.SystemActive, AllowedLedgerIDs: body.AllowedLedgerIDs,
	}
	if len(body.Reason) == 0 || len(body.Reason) > 500 || !validSecretRef(body.SecretRef) ||
		(body.ConnectorType != "WEBHOOK" && body.ConnectorType != "REST_PULL" && body.ConnectorType != "BATCH_FILE") ||
		!validConnectorSettings(body.ConnectorType, body.Settings) || system.Validate() != nil {
		writeError(w, http.StatusBadRequest, "INVALID_CONNECTOR_SYSTEM")
		return
	}
	after, _ := json.Marshal(system)
	if !audit(w, r, h.deps.Audit, principal, body.CompanyID, "CONNECTOR_SYSTEM_CREATE_REQUESTED", "connected_system", system.ID.String(),
		body.Reason, map[string]string{"status": "ACTIVE"}, nil, after) {
		return
	}
	created, err := h.deps.Connectors.Create(r.Context(), ConnectorRegistration{
		System: system, SecretRef: body.SecretRef, ConnectorType: body.ConnectorType,
		Settings: body.Settings, Reason: body.Reason,
	})
	if err != nil {
		if errors.Is(err, ErrConnectorStateConflict) {
			writeError(w, http.StatusConflict, "CONNECTOR_SYSTEM_ALREADY_EXISTS")
		} else {
			writeError(w, http.StatusServiceUnavailable, "CONNECTOR_SYSTEM_CREATE_FAILED")
		}
		return
	}
	createdJSON, _ := json.Marshal(created)
	if !audit(w, r, h.deps.Audit, principal, body.CompanyID, "CONNECTOR_SYSTEM_CREATED", "connected_system", created.ID.String(),
		body.Reason, map[string]string{"status": string(created.Status)}, nil, createdJSON) {
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) rotateConnectorSecret(w http.ResponseWriter, r *http.Request) {
	principal, ok := principal(w, r)
	if !ok {
		return
	}
	if err := h.authorizer.Require(principal, security.RoleConfigAdmin); err != nil {
		if h.auditDenied(w, r, principal, "CONNECTOR_SECRET_ROTATED", r.PathValue("id")) {
			allowed(w, err)
		}
		return
	}
	id, companyID, ok := connectorPathScope(w, r, h, principal, "CONNECTOR_SECRET_ROTATED")
	if !ok {
		return
	}
	var body struct {
		NewSecretRef string `json:"new_secret_ref"`
		Reason       string `json:"reason"`
	}
	if !decode(w, r, &body) {
		return
	}
	body.NewSecretRef = strings.TrimSpace(body.NewSecretRef)
	body.Reason = strings.TrimSpace(body.Reason)
	if !validSecretRef(body.NewSecretRef) || len(body.Reason) == 0 || len(body.Reason) > 500 {
		writeError(w, http.StatusBadRequest, "INVALID_SECRET_ROTATION")
		return
	}
	before, err := h.deps.Connectors.Get(r.Context(), principal.TenantID, companyID, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "CONNECTOR_SYSTEM_NOT_FOUND")
		return
	}
	beforeJSON, _ := json.Marshal(before)
	if !audit(w, r, h.deps.Audit, principal, companyID, "CONNECTOR_SECRET_ROTATION_REQUESTED", "connected_system", id.String(),
		body.Reason, nil, beforeJSON, nil) {
		return
	}
	grace := h.deps.ConnectorSecretGrace
	if grace <= 0 {
		grace = 15 * time.Minute
	}
	after, err := h.deps.Connectors.RotateSecret(r.Context(), principal.TenantID, companyID, id, body.NewSecretRef, time.Now().UTC().Add(grace))
	if err != nil {
		writeConnectorStoreError(w, err)
		return
	}
	afterJSON, _ := json.Marshal(after)
	if !audit(w, r, h.deps.Audit, principal, companyID, "CONNECTOR_SECRET_ROTATED", "connected_system", id.String(),
		body.Reason, map[string]string{"status": string(after.Status)}, beforeJSON, afterJSON) {
		return
	}
	writeJSON(w, http.StatusOK, after)
}

func (h *Handler) suspendConnectorSystem(w http.ResponseWriter, r *http.Request) {
	h.transitionConnectorSystem(w, r, connectors.SystemSuspended)
}

func (h *Handler) activateConnectorSystem(w http.ResponseWriter, r *http.Request) {
	h.transitionConnectorSystem(w, r, connectors.SystemActive)
}

func (h *Handler) transitionConnectorSystem(w http.ResponseWriter, r *http.Request, status connectors.SystemStatus) {
	principal, ok := principal(w, r)
	if !ok {
		return
	}
	action := "CONNECTOR_SYSTEM_ACTIVATED"
	if status == connectors.SystemSuspended {
		action = "CONNECTOR_SYSTEM_SUSPENDED"
	}
	if err := h.authorizer.Require(principal, security.RoleConfigAdmin); err != nil {
		if h.auditDenied(w, r, principal, action, r.PathValue("id")) {
			allowed(w, err)
		}
		return
	}
	id, companyID, ok := connectorPathScope(w, r, h, principal, action)
	if !ok {
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if !decode(w, r, &body) {
		return
	}
	body.Reason = strings.TrimSpace(body.Reason)
	if len(body.Reason) == 0 || len(body.Reason) > 500 {
		writeError(w, http.StatusBadRequest, "REASON_REQUIRED")
		return
	}
	before, err := h.deps.Connectors.Get(r.Context(), principal.TenantID, companyID, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "CONNECTOR_SYSTEM_NOT_FOUND")
		return
	}
	beforeJSON, _ := json.Marshal(before)
	if !audit(w, r, h.deps.Audit, principal, companyID, action+"_REQUESTED", "connected_system", id.String(),
		body.Reason, nil, beforeJSON, nil) {
		return
	}
	after, err := h.deps.Connectors.SetStatus(r.Context(), principal.TenantID, companyID, id, status)
	if err != nil {
		writeConnectorStoreError(w, err)
		return
	}
	afterJSON, _ := json.Marshal(after)
	if !audit(w, r, h.deps.Audit, principal, companyID, action, "connected_system", id.String(),
		body.Reason, map[string]string{"status": string(status)}, beforeJSON, afterJSON) {
		return
	}
	writeJSON(w, http.StatusOK, after)
}

func (h *Handler) checkConnectorSystem(w http.ResponseWriter, r *http.Request) {
	principal, ok := principal(w, r)
	if !ok {
		return
	}
	if err := h.authorizer.Require(principal, security.RoleConfigAdmin); err != nil {
		if h.auditDenied(w, r, principal, "CONNECTOR_CHECK_REQUESTED", r.PathValue("id")) {
			allowed(w, err)
		}
		return
	}
	id, companyID, ok := connectorPathScope(w, r, h, principal, "CONNECTOR_CHECK_REQUESTED")
	if !ok {
		return
	}
	if h.deps.ConnectorChecker == nil {
		writeError(w, http.StatusServiceUnavailable, "CONNECTOR_CHECK_UNAVAILABLE")
		return
	}
	system, err := h.deps.Connectors.Get(r.Context(), principal.TenantID, companyID, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "CONNECTOR_SYSTEM_NOT_FOUND")
		return
	}
	if !audit(w, r, h.deps.Audit, principal, companyID, "CONNECTOR_CHECK_REQUESTED", "connected_system", id.String(), "", nil) {
		return
	}
	err = h.deps.ConnectorChecker.CheckSystem(r.Context(), system)
	action, status := "CONNECTOR_CHECK_SUCCEEDED", http.StatusOK
	result := "ready"
	if err != nil {
		action, status, result = "CONNECTOR_CHECK_FAILED", http.StatusServiceUnavailable, "unavailable"
	}
	if !audit(w, r, h.deps.Audit, principal, companyID, action, "connected_system", id.String(), "", map[string]string{"status": result}) {
		return
	}
	if err != nil {
		writeError(w, status, "CONNECTOR_CHECK_FAILED")
		return
	}
	writeJSON(w, status, map[string]string{"system_id": id.String(), "status": result})
}

func writeConnectorStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrConnectorSystemNotFound):
		writeError(w, http.StatusNotFound, "CONNECTOR_SYSTEM_NOT_FOUND")
	case errors.Is(err, ErrConnectorStateConflict):
		writeError(w, http.StatusConflict, "CONNECTOR_STATE_CONFLICT")
	default:
		writeError(w, http.StatusServiceUnavailable, "CONNECTOR_OPERATION_FAILED")
	}
}
