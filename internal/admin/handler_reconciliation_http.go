package admin

import (
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/reconciliation"
)

func (h *Handler) createReconciliation(w http.ResponseWriter, r *http.Request) {
	principal, ok := principal(w, r)
	if !ok {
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
	res, err := h.service.CreateReconciliation(r.Context(), principal, correlationID(r), CreateReconciliationRequest{
		CompanyID: body.CompanyID, SourceSystem: body.SourceSystem, LedgerID: body.LedgerID,
		PeriodStart: body.PeriodStart, PeriodEnd: body.PeriodEnd, Currency: body.Currency, Source: body.Source,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (h *Handler) resolveDiscrepancy(w http.ResponseWriter, r *http.Request) {
	principal, ok := principal(w, r)
	if !ok {
		return
	}
	companyID, err := uuid.Parse(r.URL.Query().Get("company_id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "COMPANY_SCOPE_REQUIRED")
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
	if err := h.service.ResolveDiscrepancy(r.Context(), principal, correlationID(r), ResolveDiscrepancyRequest{
		CompanyID: companyID, ItemID: itemID, Reason: body.Reason, Evidence: body.Evidence,
	}); err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"item_id": itemID.String(), "status": "resolved"})
}
