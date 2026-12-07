package main

import (
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/connectors"
	"github.com/osmai4603-collab/accountant_integration/internal/ingestion"
)

// statusHandler resolves event status for the authenticated connector only.
// Authentication uses connector HMAC over: timestamp + "." + canonical request payload.
// Canonical payload: "<METHOD>\n<v1-path>\ntenant_id=<tenant>&company_id=<company>"
// This binds the signature to the exact scoped status query.
func statusHandler(lookup *ingestion.StatusService, secrets connectors.SecretProvider) http.Handler {
	verifier, err := connectors.NewStatusVerifier(secrets)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "status authentication unavailable"})
			return
		}
		sourceSystem := strings.TrimSpace(r.PathValue("connector"))
		eventID := strings.TrimSpace(r.PathValue("event_id"))
		tenantID := strings.TrimSpace(r.URL.Query().Get("tenant_id"))
		companyRaw := strings.TrimSpace(r.URL.Query().Get("company_id"))
		companyID, parseErr := uuid.Parse(companyRaw)
		if sourceSystem == "" || eventID == "" || tenantID == "" || parseErr != nil || companyID == uuid.Nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid status query"})
			return
		}

		if err := verifier.Verify(r.Context(), connectors.StatusAuthRequest{
			Method:       r.Method,
			SourceSystem: sourceSystem,
			EventID:      eventID,
			TenantID:     tenantID,
			CompanyID:    companyID,
			Timestamp:    r.Header.Get(connectors.DefaultTimestampHeader),
			Signature:    r.Header.Get(connectors.DefaultSignatureHeader),
		}); err != nil {
			status := http.StatusServiceUnavailable
			switch {
			case errors.Is(err, connectors.ErrInvalidTimestamp):
				status = http.StatusBadRequest
			case errors.Is(err, connectors.ErrInvalidSignature), errors.Is(err, connectors.ErrStaleTimestamp):
				status = http.StatusUnauthorized
			case errors.Is(err, connectors.ErrUnknownConnector):
				// Do not reveal whether a connector or scope exists.
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "event not found"})
				return
			}
			writeJSON(w, status, map[string]string{"error": "webhook authentication failed"})
			return
		}

		result, err := lookup.Lookup(r.Context(), ingestion.StatusQuery{
			TenantID:     tenantID,
			CompanyID:    companyID,
			SourceSystem: sourceSystem,
			EventID:      eventID,
		})
		if err != nil {
			switch {
			case errors.Is(err, ingestion.ErrStatusNotFound):
				// 404 hides existence across connector/company boundaries (anti-BOLA).
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "event not found"})
			case errors.Is(err, ingestion.ErrInvalidInbound):
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid status query"})
			default:
				writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "status lookup failed"})
			}
			return
		}
		writeJSON(w, http.StatusOK, result)
	})
}
