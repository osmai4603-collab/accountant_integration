package admin

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
)

func principal(w http.ResponseWriter, r *http.Request) (security.ActorPrincipal, bool) {
	value, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED")
		return security.ActorPrincipal{}, false
	}
	return value, true
}

func (h *Handler) companyScope(w http.ResponseWriter, r *http.Request, principal security.ActorPrincipal, action string) (uuid.UUID, bool) {
	companyID, err := uuid.Parse(strings.TrimSpace(r.URL.Query().Get("company_id")))
	if err != nil {
		writeError(w, http.StatusBadRequest, "COMPANY_SCOPE_REQUIRED")
		return uuid.Nil, false
	}
	if err := h.tenant.RequireCompany(principal, principal.TenantID, companyID); err != nil {
		if !h.auditDenied(w, r, principal, action, companyID.String()) {
			return uuid.Nil, false
		}
		writeError(w, http.StatusForbidden, "FORBIDDEN")
		return uuid.Nil, false
	}
	return companyID, true
}

func (h *Handler) auditDenied(w http.ResponseWriter, r *http.Request, principal security.ActorPrincipal, action, requestedTarget string) bool {
	role := security.Role("unknown")
	if len(principal.Roles) > 0 {
		role = principal.Roles[0]
	}
	targetID := strings.TrimSpace(requestedTarget)
	if targetID == "" || len(targetID) > 120 {
		targetID = "unscoped"
	}
	if err := h.deps.Audit.Append(r.Context(), security.AuditRecord{
		ID: uuid.New(), ActorID: principal.ActorID, ActorRole: role,
		TenantID: principal.TenantID, Action: "AUTHORIZATION_DENIED",
		TargetType: "admin_action", TargetID: action + ":" + targetID,
		Reason: "role or tenant scope denied", CorrelationID: correlationID(r),
		Details: map[string]string{"result": "denied"}, OccurredAt: time.Now().UTC(),
	}); err != nil {
		writeError(w, http.StatusServiceUnavailable, "AUDIT_UNAVAILABLE")
		return false
	}
	return true
}

func allowed(w http.ResponseWriter, err error) bool {
	if err == nil {
		return true
	}
	if errors.Is(err, security.ErrForbidden) {
		writeError(w, http.StatusForbidden, "FORBIDDEN")
	} else {
		writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED")
	}
	return false
}

func audit(w http.ResponseWriter, r *http.Request, store security.AuditLogStore, principal security.ActorPrincipal,
	companyID uuid.UUID, action, targetType, targetID, reason string, details map[string]string,
	states ...json.RawMessage) bool {
	var before, after json.RawMessage
	if len(states) > 0 {
		before = states[0]
	}
	if len(states) > 1 {
		after = states[1]
	}
	role := security.Role("unknown")
	if len(principal.Roles) > 0 {
		role = principal.Roles[0]
	}
	reason = security.LogRedactor{}.Redact(strings.TrimSpace(reason))
	if len(reason) > 500 {
		reason = reason[:500]
	}
	record := security.AuditRecord{ID: uuid.New(), ActorID: principal.ActorID, ActorRole: role,
		TenantID: principal.TenantID, CompanyID: &companyID, Action: action,
		TargetType: targetType, TargetID: targetID, Reason: reason,
		CorrelationID: correlationID(r), BeforeState: before, AfterState: after,
		Details: security.SafeAuditDetails(details), OccurredAt: time.Now().UTC()}
	if err := store.Append(r.Context(), record); err != nil {
		writeError(w, http.StatusServiceUnavailable, "AUDIT_UNAVAILABLE")
		return false
	}
	return true
}

func correlationID(r *http.Request) string {
	value := strings.TrimSpace(r.Header.Get("X-Correlation-ID"))
	if len(value) > 100 {
		return uuid.NewString()
	}
	for _, char := range value {
		if !((char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '-' || char == '_') {
			return uuid.NewString()
		}
	}
	if value == "" {
		return uuid.NewString()
	}
	return value
}

func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeError(w, http.StatusBadRequest, "INVALID_JSON")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}
