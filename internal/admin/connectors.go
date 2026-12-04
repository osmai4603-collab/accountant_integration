package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/connectors"
	"github.com/osmai4603-collab/accountant_integration/internal/netguard"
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

func connectorCompanyScope(w http.ResponseWriter, r *http.Request, h *Handler, p security.ActorPrincipal, action string) (uuid.UUID, bool) {
	companyID, err := uuid.Parse(strings.TrimSpace(r.URL.Query().Get("company_id")))
	if err != nil {
		writeError(w, http.StatusBadRequest, "COMPANY_SCOPE_REQUIRED")
		return uuid.Nil, false
	}
	if err := h.tenant.RequireCompany(p, p.TenantID, companyID); err != nil {
		if h.auditDenied(w, r, p, action, companyID.String()) {
			writeError(w, http.StatusForbidden, "FORBIDDEN")
		}
		return uuid.Nil, false
	}
	return companyID, true
}

func connectorPathScope(w http.ResponseWriter, r *http.Request, h *Handler, p security.ActorPrincipal, action string) (uuid.UUID, uuid.UUID, bool) {
	id, err := uuid.Parse(strings.TrimSpace(r.PathValue("id")))
	if err != nil || id == uuid.Nil {
		writeError(w, http.StatusBadRequest, "INVALID_CONNECTOR_SYSTEM_ID")
		return uuid.Nil, uuid.Nil, false
	}
	companyID, ok := connectorCompanyScope(w, r, h, p, action)
	return id, companyID, ok
}

func validSecretRef(value string) bool {
	if len(value) == 0 || len(value) > 200 {
		return false
	}
	for _, char := range value {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') || strings.ContainsRune("._:/-", char) {
			continue
		}
		return false
	}
	return true
}

func validConnectorSettings(kind string, raw json.RawMessage) bool {
	if !json.Valid(raw) {
		return false
	}
	var settings map[string]json.RawMessage
	if json.Unmarshal(raw, &settings) != nil || settings == nil {
		return false
	}
	if kind != "REST_PULL" {
		return len(settings) == 0
	}
	for key, value := range settings {
		switch key {
		case "base_url", "check_url":
			var text string
			if json.Unmarshal(value, &text) != nil {
				return false
			}
			parsed, err := url.ParseRequestURI(text)
			if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil || parsed.Fragment != "" {
				return false
			}
		case "allowed_hosts":
			var hosts []string
			if json.Unmarshal(value, &hosts) != nil || len(hosts) == 0 {
				return false
			}
			for _, host := range hosts {
				if strings.TrimSpace(host) != host || host == "" || strings.ContainsAny(host, "/:@?#[]*") {
					return false
				}
			}
		case "require_https":
			var enabled bool
			if json.Unmarshal(value, &enabled) != nil || !enabled {
				return false
			}
		case "page_limit":
			var limit int
			if json.Unmarshal(value, &limit) != nil || limit < 1 || limit > 10000 {
				return false
			}
		case "retries":
			var retries int
			if json.Unmarshal(value, &retries) != nil || retries < 0 || retries > 10 {
				return false
			}
		case "cursor_param":
			var cursor string
			if json.Unmarshal(value, &cursor) != nil || len(cursor) > 100 {
				return false
			}
		case "oauth":
			var oauth struct {
				TokenURL               string   `json:"token_url"`
				AllowedHosts           []string `json:"allowed_hosts"`
				ClientID               string   `json:"client_id"`
				ClientSecretRef        string   `json:"client_secret_ref"`
				InitialRefreshTokenRef string   `json:"initial_refresh_token_ref"`
				Scope                  string   `json:"scope"`
				Grant                  string   `json:"grant"`
			}
			decoder := json.NewDecoder(bytes.NewReader(value))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&oauth) != nil || oauth.ClientID == "" || !validSecretRef(oauth.ClientSecretRef) ||
				len(oauth.AllowedHosts) == 0 || (oauth.Grant != "client_credentials" && oauth.Grant != "refresh_token") ||
				(oauth.Grant == "refresh_token" && !validSecretRef(oauth.InitialRefreshTokenRef)) {
				return false
			}
			tokenURL, err := url.Parse(oauth.TokenURL)
			if err != nil || tokenURL.Scheme != "https" || tokenURL.Host == "" ||
				tokenURL.User != nil || tokenURL.Fragment != "" ||
				netguard.ValidateURLHost(tokenURL.Hostname(), oauth.AllowedHosts) != nil {
				return false
			}
		default:
			return false
		}
	}
	baseRaw, base := settings["base_url"]
	hostsRaw, allowedHosts := settings["allowed_hosts"]
	requireHTTPS, configuredHTTPS := settings["require_https"]
	var httpsEnabled bool
	if !base || !allowedHosts || !configuredHTTPS || json.Unmarshal(requireHTTPS, &httpsEnabled) != nil || !httpsEnabled {
		return false
	}
	var baseURL string
	var hosts []string
	if json.Unmarshal(baseRaw, &baseURL) != nil || json.Unmarshal(hostsRaw, &hosts) != nil {
		return false
	}
	parsedBase, err := url.Parse(baseURL)
	if err != nil || parsedBase.Scheme != "https" || netguard.ValidateURLHost(parsedBase.Hostname(), hosts) != nil {
		return false
	}
	if checkRaw, exists := settings["check_url"]; exists {
		var checkURL string
		if json.Unmarshal(checkRaw, &checkURL) != nil {
			return false
		}
		parsedCheck, err := url.Parse(checkURL)
		if err != nil || parsedCheck.Scheme != "https" || netguard.ValidateURLHost(parsedCheck.Hostname(), hosts) != nil {
			return false
		}
	}
	return true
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
