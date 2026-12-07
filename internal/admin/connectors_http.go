package admin

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"
	adminport "github.com/osmai4603-collab/accountant_integration/internal/admin/port"
	"github.com/osmai4603-collab/accountant_integration/internal/connectors"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
)

// Type aliases and errors for backward compatibility; canonical definitions live in internal/connectors.
type ConnectorRegistration = connectors.ConnectorRegistration
type ConnectorAdminStore = adminport.ConnectorAdminStore
type ConnectorSystemChecker = adminport.ConnectorSystemChecker

var (
	ErrConnectorSystemNotFound = connectors.ErrConnectorSystemNotFound
	ErrConnectorStateConflict  = connectors.ErrConnectorStateConflict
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
	p, ok := principal(w, r)
	if !ok {
		return
	}
	companyID, err := uuid.Parse(strings.TrimSpace(r.URL.Query().Get("company_id")))
	if err != nil {
		writeError(w, http.StatusBadRequest, "COMPANY_SCOPE_REQUIRED")
		return
	}
	systems, err := h.service.ListConnectorSystems(r.Context(), p, correlationID(r), companyID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"systems": systems})
}

func (h *Handler) createConnectorSystem(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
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
	created, err := h.service.CreateConnectorSystem(r.Context(), p, correlationID(r), CreateConnectorSystemRequest{
		CompanyID: body.CompanyID, SourceSystem: body.SourceSystem, SystemType: body.SystemType,
		AllowedLedgerIDs: body.AllowedLedgerIDs, SecretRef: body.SecretRef, ConnectorType: body.ConnectorType,
		Settings: body.Settings, Reason: body.Reason,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) rotateConnectorSecret(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, companyID, ok := connectorPathIDs(w, r)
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
	after, err := h.service.RotateConnectorSecret(r.Context(), p, correlationID(r), companyID, id, body.NewSecretRef, body.Reason)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, after)
}

func (h *Handler) suspendConnectorSystem(w http.ResponseWriter, r *http.Request) {
	h.transitionConnectorSystemHTTP(w, r, connectors.SystemSuspended)
}

func (h *Handler) activateConnectorSystem(w http.ResponseWriter, r *http.Request) {
	h.transitionConnectorSystemHTTP(w, r, connectors.SystemActive)
}

func (h *Handler) transitionConnectorSystemHTTP(w http.ResponseWriter, r *http.Request, status connectors.SystemStatus) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, companyID, ok := connectorPathIDs(w, r)
	if !ok {
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if !decode(w, r, &body) {
		return
	}
	after, err := h.service.TransitionConnectorSystem(r.Context(), p, correlationID(r), companyID, id, status, body.Reason)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, after)
}

func (h *Handler) checkConnectorSystem(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, companyID, ok := connectorPathIDs(w, r)
	if !ok {
		return
	}
	if err := h.service.CheckConnectorSystem(r.Context(), p, correlationID(r), companyID, id); err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"system_id": id.String(), "status": "ready"})
}

func connectorPathIDs(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	id, err := uuid.Parse(strings.TrimSpace(r.PathValue("id")))
	if err != nil || id == uuid.Nil {
		writeError(w, http.StatusBadRequest, "INVALID_CONNECTOR_SYSTEM_ID")
		return uuid.Nil, uuid.Nil, false
	}
	companyID, err := uuid.Parse(strings.TrimSpace(r.URL.Query().Get("company_id")))
	if err != nil {
		writeError(w, http.StatusBadRequest, "COMPANY_SCOPE_REQUIRED")
		return uuid.Nil, uuid.Nil, false
	}
	return id, companyID, true
}
