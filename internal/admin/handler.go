package admin

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/reconciliation"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
)

type ReconciliationRunner interface {
	Run(context.Context, reconciliation.RunRequest) (reconciliation.Run, error)
}

type DiscrepancyResolver interface {
	ResolveDiscrepancy(context.Context, string, uuid.UUID, uuid.UUID, string, string, string) error
}

type Dependencies struct {
	Events               EventStore
	Replay               ReplayRunner
	Reconciliation       ReconciliationRunner
	Discrepancies        DiscrepancyResolver
	UFIS                 UFISAdminStore
	Connectors           ConnectorAdminStore
	ConnectorChecker     ConnectorSystemChecker
	ConnectorSecretGrace time.Duration
	Audit                security.AuditLogStore
	Verifier             *security.Verifier
	// CursorHMACSecret signs and verifies ListEvents pagination cursors.
	// When empty, NewHandler generates an isolated process-local random key.
	CursorHMACSecret []byte
}

type Handler struct {
	deps         Dependencies
	authorizer   security.Authorizer
	tenant       security.TenantGuard
	cursorSecret []byte
}

func NewHandler(deps Dependencies) (*Handler, error) {
	if deps.Events == nil || deps.Replay == nil || deps.Reconciliation == nil || deps.Discrepancies == nil || deps.Audit == nil || deps.Verifier == nil {
		return nil, errors.New("admin: event, replay, reconciliation, discrepancy, audit, and token services are required")
	}
	cursorSecret := bytes.Clone(deps.CursorHMACSecret)
	if len(cursorSecret) == 0 {
		cursorSecret = make([]byte, sha256.Size)
		if _, err := rand.Read(cursorSecret); err != nil {
			return nil, err
		}
	}
	return &Handler{deps: deps, cursorSecret: cursorSecret}, nil
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.Handle("GET /admin/v1/events", h.deps.Verifier.Middleware(http.HandlerFunc(h.listEvents)))
	mux.Handle("POST /admin/v1/events/{id}/replay", h.deps.Verifier.Middleware(http.HandlerFunc(h.replay)))
	mux.Handle("POST /admin/v1/reconciliation/runs", h.deps.Verifier.Middleware(http.HandlerFunc(h.createReconciliation)))
	mux.Handle("POST /admin/v1/reconciliation/items/{id}/resolve", h.deps.Verifier.Middleware(http.HandlerFunc(h.resolveDiscrepancy)))
	if h.deps.UFIS != nil {
		registerUFISAdminRoutes(mux, h.deps.Verifier, h)
	}
	if h.deps.Connectors != nil {
		registerConnectorAdminRoutes(mux, h.deps.Verifier, h)
	}
}

func (h *Handler) createReconciliation(w http.ResponseWriter, r *http.Request) {
	principal, ok := principal(w, r)
	if !ok {
		return
	}
	if err := h.authorizer.Require(principal, security.RoleConfigAdmin); err != nil {
		if !h.auditDenied(w, r, principal, "RECONCILIATION_RUN_REQUESTED", "reconciliation_run") {
			return
		}
		allowed(w, err)
		return
	}
	var body struct {
		CompanyID    uuid.UUID                     `json:"company_id"`
		SourceSystem string                        `json:"source_system"`
		LedgerID     string                        `json:"ledger_id"`
		PeriodStart  time.Time                     `json:"period_start"`
		PeriodEnd    time.Time                     `json:"period_end"`
		Currency     string                        `json:"currency"`
		Source       []reconciliation.SourceRecord `json:"source"`
	}
	if !decode(w, r, &body) {
		return
	}
	if err := h.tenant.RequireCompany(principal, principal.TenantID, body.CompanyID); err != nil {
		if !h.auditDenied(w, r, principal, "RECONCILIATION_RUN_REQUESTED", body.CompanyID.String()) {
			return
		}
		allowed(w, err)
		return
	}
	runID := uuid.New()
	request := reconciliation.RunRequest{RunID: runID, TenantID: principal.TenantID,
		CompanyID: body.CompanyID, SourceSystem: body.SourceSystem, LedgerID: body.LedgerID,
		PeriodStart: body.PeriodStart, PeriodEnd: body.PeriodEnd, Currency: body.Currency, Source: body.Source}
	if err := request.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_RECONCILIATION_REQUEST")
		return
	}
	if !audit(w, r, h.deps.Audit, principal, body.CompanyID, "RECONCILIATION_RUN_REQUESTED", "reconciliation_run", runID.String(), "",
		map[string]string{"run_id": runID.String(), "result": "requested"}) {
		return
	}
	run, err := h.deps.Reconciliation.Run(r.Context(), request)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "RECONCILIATION_FAILED")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"run_id": run.ID, "source_count": run.SourceCount,
		"integration_count": run.IntegrationCount, "posted_count": run.PostedCount,
		"discrepancies": run.Discrepancies,
	})
}

func (h *Handler) resolveDiscrepancy(w http.ResponseWriter, r *http.Request) {
	principal, ok := principal(w, r)
	if !ok {
		return
	}
	if err := h.authorizer.Require(principal, security.RoleConfigAdmin); err != nil {
		if !h.auditDenied(w, r, principal, "DISCREPANCY_RESOLUTION_REQUESTED", r.PathValue("id")) {
			return
		}
		allowed(w, err)
		return
	}
	companyID, ok := h.companyScope(w, r, principal, "DISCREPANCY_RESOLUTION_REQUESTED")
	if !ok {
		return
	}
	itemID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ITEM_ID")
		return
	}
	var body struct {
		Reason   string `json:"reason"`
		Evidence string `json:"evidence_reference"`
	}
	if !decode(w, r, &body) {
		return
	}
	if err := (reconciliation.RunRequest{}).ValidateResolution(principal.ActorID, body.Reason, body.Evidence); err != nil {
		writeError(w, http.StatusBadRequest, "RESOLUTION_EVIDENCE_REQUIRED")
		return
	}
	if !audit(w, r, h.deps.Audit, principal, companyID, "DISCREPANCY_RESOLUTION_REQUESTED", "reconciliation_item", itemID.String(),
		body.Reason, map[string]string{"item_id": itemID.String()}) {
		return
	}
	if err := h.deps.Discrepancies.ResolveDiscrepancy(r.Context(), principal.TenantID, companyID, itemID, principal.ActorID, body.Reason, body.Evidence); err != nil {
		if errors.Is(err, reconciliation.ErrDiscrepancyNotFound) {
			writeError(w, http.StatusNotFound, "DISCREPANCY_NOT_FOUND")
		} else {
			writeError(w, http.StatusServiceUnavailable, "DISCREPANCY_RESOLUTION_FAILED")
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"item_id": itemID.String(), "status": "resolved"})
}
