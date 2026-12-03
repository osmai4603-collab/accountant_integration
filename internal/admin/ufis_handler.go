package admin

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
)

func registerUFISAdminRoutes(mux *http.ServeMux, verifier *security.Verifier, handler *Handler) {
	for _, path := range []struct {
		path string
		kind UFISKind
	}{
		{"/admin/v1/ufis/rules", UFISRule},
		{"/admin/v1/ufis/mappings", UFISMapping},
	} {
		kind := path.kind
		mux.Handle("GET "+path.path, verifier.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			handler.listUFISVersions(w, r, kind)
		})))
		mux.Handle("POST "+path.path, verifier.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			handler.createUFISDraft(w, r, kind, nil)
		})))
	}
	mux.Handle("POST /admin/v1/ufis/{kind}/{id}/publish", verifier.Middleware(http.HandlerFunc(handler.publishUFISVersion)))
	mux.Handle("POST /admin/v1/ufis/{kind}/{id}/suspend", verifier.Middleware(http.HandlerFunc(handler.suspendUFISVersion)))
	mux.Handle("POST /admin/v1/ufis/{kind}/{id}/resume", verifier.Middleware(http.HandlerFunc(handler.resumeUFISVersion)))
	mux.Handle("POST /admin/v1/ufis/{kind}/{id}/retire", verifier.Middleware(http.HandlerFunc(handler.retireUFISVersion)))
	mux.Handle("POST /admin/v1/ufis/{kind}/{id}/supersede", verifier.Middleware(http.HandlerFunc(handler.supersedeUFISVersion)))
	mux.Handle("POST /admin/v1/ufis/{kind}/{id}/republish", verifier.Middleware(http.HandlerFunc(handler.republishUFISVersion)))
}

func (h *Handler) listUFISVersions(w http.ResponseWriter, r *http.Request, kind UFISKind) {
	principal, ok := principal(w, r)
	if !ok {
		return
	}
	if err := h.authorizer.Require(principal, security.RoleReadOnlyAudit, security.RoleReplayOperator, security.RoleConfigAdmin); err != nil {
		if h.auditDenied(w, r, principal, "UFIS_VERSIONS_LISTED", string(kind)) {
			allowed(w, err)
		}
		return
	}
	versions, err := h.deps.UFIS.ListVersions(r.Context(), principal.TenantID, principal.CompanyIDs, kind)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "UFIS_QUERY_FAILED")
		return
	}
	if !auditUFIS(w, r, h.deps.Audit, principal, "UFIS_VERSIONS_LISTED", string(kind), "", nil, nil) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": versions})
}

func (h *Handler) createUFISDraft(w http.ResponseWriter, r *http.Request, kind UFISKind, supersedes *uuid.UUID) {
	principal, ok := principal(w, r)
	if !ok {
		return
	}
	if err := h.authorizer.Require(principal, security.RoleConfigAdmin); err != nil {
		if h.auditDenied(w, r, principal, "UFIS_DRAFT_CREATED", string(kind)) {
			allowed(w, err)
		}
		return
	}
	var body struct {
		Reason     string          `json:"reason"`
		Definition json.RawMessage `json:"definition"`
	}
	if !decode(w, r, &body) {
		return
	}
	body.Reason = strings.TrimSpace(body.Reason)
	if body.Reason == "" || len(body.Reason) > 500 {
		writeError(w, http.StatusBadRequest, "REASON_REQUIRED")
		return
	}
	if err := validateDefinitionStrict(kind, body.Definition); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_UFIS_DEFINITION")
		return
	}
	if err := h.requireDefinitionScope(principal, kind, body.Definition); err != nil {
		if h.auditDenied(w, r, principal, "UFIS_DRAFT_CREATED", string(kind)) {
			writeError(w, http.StatusForbidden, "FORBIDDEN")
		}
		return
	}
	if !auditUFIS(w, r, h.deps.Audit, principal, "UFIS_DRAFT_CREATED", string(kind), body.Reason, nil, body.Definition) {
		return
	}
	version, err := h.deps.UFIS.CreateDraft(r.Context(), kind, body.Definition, principal.ActorID,
		string(security.RoleConfigAdmin), body.Reason, supersedes)
	if err != nil {
		writeUFISError(w, err)
		return
	}
	afterJSON, _ := json.Marshal(version)
	if !auditUFIS(w, r, h.deps.Audit, principal, "UFIS_DRAFT_CREATED_COMPLETED", version.ID.String(),
		body.Reason, nil, afterJSON) {
		return
	}
	writeJSON(w, http.StatusCreated, version)
}

func (h *Handler) publishUFISVersion(w http.ResponseWriter, r *http.Request) {
	h.transitionUFISVersion(w, r, "PUBLISH", "UFIS_VERSION_PUBLISHED")
}

func (h *Handler) suspendUFISVersion(w http.ResponseWriter, r *http.Request) {
	h.transitionUFISVersion(w, r, "SUSPEND", "UFIS_VERSION_SUSPENDED")
}

func (h *Handler) resumeUFISVersion(w http.ResponseWriter, r *http.Request) {
	h.transitionUFISVersion(w, r, "RESUME", "UFIS_VERSION_RESUMED")
}

func (h *Handler) retireUFISVersion(w http.ResponseWriter, r *http.Request) {
	h.transitionUFISVersion(w, r, "RETIRE", "UFIS_VERSION_RETIRED")
}

func (h *Handler) transitionUFISVersion(w http.ResponseWriter, r *http.Request, action, auditAction string) {
	principal, ok := principal(w, r)
	if !ok {
		return
	}
	if err := h.authorizer.Require(principal, security.RoleConfigAdmin); err != nil {
		if h.auditDenied(w, r, principal, auditAction, r.PathValue("id")) {
			allowed(w, err)
		}
		return
	}
	kind, id, valid := ufisPathTarget(r)
	if !valid {
		writeError(w, http.StatusBadRequest, "INVALID_UFIS_VERSION_ID")
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if !decode(w, r, &body) {
		return
	}
	body.Reason = strings.TrimSpace(body.Reason)
	if body.Reason == "" || len(body.Reason) > 500 {
		writeError(w, http.StatusBadRequest, "REASON_REQUIRED")
		return
	}
	before, err := h.deps.UFIS.GetVersion(r.Context(), principal.TenantID, principal.CompanyIDs, kind, id)
	if err != nil {
		writeUFISError(w, err)
		return
	}
	beforeJSON, _ := json.Marshal(before)
	if !auditUFIS(w, r, h.deps.Audit, principal, auditAction, id.String(), body.Reason, beforeJSON, nil) {
		return
	}
	after, err := h.deps.UFIS.Transition(r.Context(), principal.TenantID, principal.CompanyIDs, kind, id,
		action, principal.ActorID, string(security.RoleConfigAdmin), body.Reason)
	if err != nil {
		writeUFISError(w, err)
		return
	}
	afterJSON, _ := json.Marshal(after)
	if !auditUFIS(w, r, h.deps.Audit, principal, auditAction+"_COMPLETED", id.String(), body.Reason, beforeJSON, afterJSON) {
		return
	}
	writeJSON(w, http.StatusOK, after)
}

func (h *Handler) supersedeUFISVersion(w http.ResponseWriter, r *http.Request) {
	principal, ok := principal(w, r)
	if !ok {
		return
	}
	if err := h.authorizer.Require(principal, security.RoleConfigAdmin); err != nil {
		if h.auditDenied(w, r, principal, "UFIS_VERSION_SUPERSEDED", r.PathValue("id")) {
			allowed(w, err)
		}
		return
	}
	kind, id, valid := ufisPathTarget(r)
	if !valid {
		writeError(w, http.StatusBadRequest, "INVALID_UFIS_VERSION_ID")
		return
	}
	var body struct {
		Reason     string          `json:"reason"`
		Definition json.RawMessage `json:"definition"`
	}
	if !decode(w, r, &body) {
		return
	}
	body.Reason = strings.TrimSpace(body.Reason)
	if body.Reason == "" || len(body.Reason) > 500 || validateDefinitionStrict(kind, body.Definition) != nil {
		writeError(w, http.StatusBadRequest, "INVALID_UFIS_DEFINITION_OR_REASON")
		return
	}
	parent, err := h.deps.UFIS.GetVersion(r.Context(), principal.TenantID, principal.CompanyIDs, kind, id)
	if err != nil {
		writeUFISError(w, err)
		return
	}
	if parent.Status != "PUBLISHED" && parent.Status != "SUSPENDED" {
		writeError(w, http.StatusConflict, "UFIS_VERSION_NOT_PUBLISHED")
		return
	}
	if err := h.requireDefinitionScope(principal, kind, body.Definition); err != nil {
		writeError(w, http.StatusForbidden, "FORBIDDEN")
		return
	}
	if !sameDefinitionScope(parent.Definition, kind, body.Definition) {
		writeError(w, http.StatusBadRequest, "SUPERSEDE_SCOPE_MISMATCH")
		return
	}
	beforeJSON, _ := json.Marshal(parent)
	if !auditUFIS(w, r, h.deps.Audit, principal, "UFIS_VERSION_SUPERSEDED", id.String(), body.Reason, beforeJSON, body.Definition) {
		return
	}
	version, err := h.deps.UFIS.CreateDraft(r.Context(), kind, body.Definition, principal.ActorID,
		string(security.RoleConfigAdmin), body.Reason, &id)
	if err != nil {
		writeUFISError(w, err)
		return
	}
	afterJSON, _ := json.Marshal(version)
	if !auditUFIS(w, r, h.deps.Audit, principal, "UFIS_VERSION_SUPERSEDED_COMPLETED", version.ID.String(),
		body.Reason, beforeJSON, afterJSON) {
		return
	}
	writeJSON(w, http.StatusCreated, version)
}

func (h *Handler) republishUFISVersion(w http.ResponseWriter, r *http.Request) {
	principal, ok := principal(w, r)
	if !ok {
		return
	}
	if err := h.authorizer.Require(principal, security.RoleConfigAdmin); err != nil {
		if h.auditDenied(w, r, principal, "UFIS_VERSION_REPUBLISHED", r.PathValue("id")) {
			allowed(w, err)
		}
		return
	}
	kind, id, valid := ufisPathTarget(r)
	if !valid {
		writeError(w, http.StatusBadRequest, "INVALID_UFIS_VERSION_ID")
		return
	}
	var body struct {
		Version       string     `json:"version"`
		EffectiveFrom time.Time  `json:"effective_from"`
		EffectiveTo   *time.Time `json:"effective_to,omitempty"`
		Reason        string     `json:"reason"`
	}
	if !decode(w, r, &body) {
		return
	}
	body.Version, body.Reason = strings.TrimSpace(body.Version), strings.TrimSpace(body.Reason)
	if body.Version == "" || body.Reason == "" || len(body.Reason) > 500 || body.EffectiveFrom.IsZero() ||
		(body.EffectiveTo != nil && !body.EffectiveTo.After(body.EffectiveFrom)) {
		writeError(w, http.StatusBadRequest, "INVALID_REPUBLISH_REQUEST")
		return
	}
	old, err := h.deps.UFIS.GetVersion(r.Context(), principal.TenantID, principal.CompanyIDs, kind, id)
	if err != nil {
		writeUFISError(w, err)
		return
	}
	if old.Status != "PUBLISHED" && old.Status != "SUSPENDED" && old.Status != "RETIRED" {
		writeError(w, http.StatusConflict, "UFIS_VERSION_NOT_REPUBLISHABLE")
		return
	}
	definition, err := cloneUFISDefinition(kind, old.Definition, body.Version, body.EffectiveFrom, body.EffectiveTo)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "UFIS_VERSION_INVALID")
		return
	}
	if !auditUFIS(w, r, h.deps.Audit, principal, "UFIS_VERSION_REPUBLISHED", id.String(), body.Reason, old.Definition, definition) {
		return
	}
	supersedes := &id
	version, err := h.deps.UFIS.CreateDraft(r.Context(), kind, definition, principal.ActorID,
		string(security.RoleConfigAdmin), body.Reason, supersedes)
	if err != nil {
		writeUFISError(w, err)
		return
	}
	afterJSON, _ := json.Marshal(version)
	if !auditUFIS(w, r, h.deps.Audit, principal, "UFIS_VERSION_REPUBLISHED_COMPLETED", version.ID.String(),
		body.Reason, old.Definition, afterJSON) {
		return
	}
	writeJSON(w, http.StatusCreated, version)
}

func (h *Handler) requireDefinitionScope(principal security.ActorPrincipal, kind UFISKind, raw json.RawMessage) error {
	var scope UFISScope
	if kind == UFISRule {
		var definition FinancialRuleDefinition
		if json.Unmarshal(raw, &definition) != nil {
			return ErrInvalidUFISDefinition
		}
		scope = definition.Scope
	} else {
		var definition AccountingMappingDefinition
		if json.Unmarshal(raw, &definition) != nil {
			return ErrInvalidUFISDefinition
		}
		scope = definition.Scope
	}
	switch scope.Type {
	case "GLOBAL":
		return nil
	case "TENANT":
		if scope.TenantID != principal.TenantID {
			return security.ErrForbidden
		}
		return nil
	case "COMPANY":
		return h.tenant.RequireCompany(principal, scope.TenantID, *scope.CompanyID)
	default:
		return ErrInvalidUFISDefinition
	}
}

func validateDefinitionStrict(kind UFISKind, raw json.RawMessage) error {
	if !json.Valid(raw) {
		return ErrInvalidUFISDefinition
	}
	var target any
	switch kind {
	case UFISRule:
		target = &FinancialRuleDefinition{}
	case UFISMapping:
		target = &AccountingMappingDefinition{}
	default:
		return ErrInvalidUFISDefinition
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return ErrInvalidUFISDefinition
	}
	return ValidateUFISDefinition(kind, raw)
}

func ufisPathTarget(r *http.Request) (UFISKind, uuid.UUID, bool) {
	var kind UFISKind
	switch r.PathValue("kind") {
	case "rules":
		kind = UFISRule
	case "mappings":
		kind = UFISMapping
	default:
		return "", uuid.Nil, false
	}
	id, err := uuid.Parse(strings.TrimSpace(r.PathValue("id")))
	return kind, id, err == nil && id != uuid.Nil
}

func sameDefinitionScope(old json.RawMessage, kind UFISKind, next json.RawMessage) bool {
	type storedScope struct {
		ScopeType string     `json:"scope_type"`
		TenantID  string     `json:"tenant_id"`
		CompanyID *uuid.UUID `json:"company_id"`
	}
	var existing storedScope
	if json.Unmarshal(old, &existing) != nil {
		return false
	}
	var scope UFISScope
	if kind == UFISRule {
		var definition FinancialRuleDefinition
		if json.Unmarshal(next, &definition) != nil {
			return false
		}
		scope = definition.Scope
	} else {
		var definition AccountingMappingDefinition
		if json.Unmarshal(next, &definition) != nil {
			return false
		}
		scope = definition.Scope
	}
	return existing.ScopeType == scope.Type && existing.TenantID == scope.TenantID && sameOptionalUUID(existing.CompanyID, scope.CompanyID)
}

func sameOptionalUUID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func cloneUFISDefinition(kind UFISKind, raw json.RawMessage, version string, from time.Time, to *time.Time) (json.RawMessage, error) {
	var definition any
	switch kind {
	case UFISRule:
		var stored struct {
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
			ScopeType            string          `json:"scope_type"`
			TenantID             *string         `json:"tenant_id"`
			CompanyID            *uuid.UUID      `json:"company_id"`
			KnowledgeReleaseID   *uuid.UUID      `json:"knowledge_release_id"`
		}
		if err := json.Unmarshal(raw, &stored); err != nil {
			return nil, err
		}
		d := FinancialRuleDefinition{RuleID: stored.RuleID, Version: version, NameAr: stored.NameAr,
			Description: stored.Description, EventCode: stored.EventCode, EligibilityPredicate: stored.EligibilityPredicate,
			RecognitionBasis: stored.RecognitionBasis, MeasurementBasis: stored.MeasurementBasis,
			ReasonCode: stored.ReasonCode, Outcome: stored.Outcome, ReversalPolicy: stored.ReversalPolicy,
			Scope:              scopeFromStored(stored.ScopeType, stored.TenantID, stored.CompanyID),
			KnowledgeReleaseID: stored.KnowledgeReleaseID, EffectiveFrom: from, EffectiveTo: to}
		definition = d
	case UFISMapping:
		var stored struct {
			MappingID          string          `json:"mapping_id"`
			Version            string          `json:"version"`
			FinancialEventCode string          `json:"financial_event_code"`
			NameAr             string          `json:"name_ar"`
			Description        string          `json:"description"`
			JournalTemplate    json.RawMessage `json:"journal_template"`
			FunctionalCurrency string          `json:"functional_currency"`
			ExchangeRateSource *string         `json:"exchange_rate_source"`
			ScopeType          string          `json:"scope_type"`
			TenantID           *string         `json:"tenant_id"`
			CompanyID          *uuid.UUID      `json:"company_id"`
			KnowledgeReleaseID *uuid.UUID      `json:"knowledge_release_id"`
		}
		if err := json.Unmarshal(raw, &stored); err != nil {
			return nil, err
		}
		exchange := ""
		if stored.ExchangeRateSource != nil {
			exchange = *stored.ExchangeRateSource
		}
		d := AccountingMappingDefinition{MappingID: stored.MappingID, Version: version,
			FinancialEventCode: stored.FinancialEventCode, NameAr: stored.NameAr, Description: stored.Description,
			JournalTemplate: stored.JournalTemplate, FunctionalCurrency: stored.FunctionalCurrency,
			ExchangeRateSource: exchange, Scope: scopeFromStored(stored.ScopeType, stored.TenantID, stored.CompanyID),
			KnowledgeReleaseID: stored.KnowledgeReleaseID, EffectiveFrom: from, EffectiveTo: to}
		definition = d
	default:
		return nil, ErrInvalidUFISDefinition
	}
	result, err := json.Marshal(definition)
	return result, err
}

func scopeFromStored(scopeType string, tenant *string, company *uuid.UUID) UFISScope {
	result := UFISScope{Type: scopeType, CompanyID: company}
	if tenant != nil {
		result.TenantID = *tenant
	}
	return result
}

func auditUFIS(w http.ResponseWriter, r *http.Request, store security.AuditLogStore,
	principal security.ActorPrincipal, action, target, reason string, before, after json.RawMessage) bool {
	role := security.Role("unknown")
	if len(principal.Roles) > 0 {
		role = principal.Roles[0]
	}
	record := security.AuditRecord{
		ID: uuid.New(), ActorID: principal.ActorID, ActorRole: role, TenantID: principal.TenantID,
		Action: action, TargetType: "ufis_version", TargetID: target,
		Reason: security.LogRedactor{}.Redact(strings.TrimSpace(reason)), CorrelationID: correlationID(r),
		BeforeState: before, AfterState: after, OccurredAt: time.Now().UTC(),
	}
	if record.TargetID == "" {
		record.TargetID = string(action)
	}
	if err := store.Append(r.Context(), record); err != nil {
		writeError(w, http.StatusServiceUnavailable, "AUDIT_UNAVAILABLE")
		return false
	}
	return true
}

func writeUFISError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrUFISVersionNotFound):
		writeError(w, http.StatusNotFound, "UFIS_VERSION_NOT_FOUND")
	case errors.Is(err, ErrUFISStateConflict):
		writeError(w, http.StatusConflict, "UFIS_STATE_CONFLICT")
	case errors.Is(err, ErrInvalidUFISDefinition):
		writeError(w, http.StatusBadRequest, "INVALID_UFIS_DEFINITION")
	default:
		writeError(w, http.StatusServiceUnavailable, "UFIS_OPERATION_FAILED")
	}
}
