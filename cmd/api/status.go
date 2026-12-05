package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/connectors"
	"github.com/osmai4603-collab/accountant_integration/internal/ingestion"
)

// statusHandler resolves event status for the authenticated connector only.
// Authentication uses connector HMAC over: timestamp + "." + canonical request payload.
// Canonical payload: "<METHOD>\n<v1-path>\ntenant_id=<tenant>&company_id=<company>"
// This binds the signature to the exact scoped status query.
func statusHandler(lookup *ingestion.StatusService, secrets connectors.SecretProvider) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sourceSystem := strings.TrimSpace(r.PathValue("connector"))
		eventID := strings.TrimSpace(r.PathValue("event_id"))
		tenantID := strings.TrimSpace(r.URL.Query().Get("tenant_id"))
		companyRaw := strings.TrimSpace(r.URL.Query().Get("company_id"))
		companyID, err := uuid.Parse(companyRaw)
		if sourceSystem == "" || eventID == "" || tenantID == "" || err != nil || companyID == uuid.Nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid status query"})
			return
		}

		if err := verifyStatusSignature(r, secrets, sourceSystem, tenantID, companyRaw, eventID); err != nil {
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

func verifyStatusSignature(r *http.Request, secrets connectors.SecretProvider, sourceSystem, tenantID, companyID, eventID string) error {
	timestamp := strings.TrimSpace(r.Header.Get(connectors.DefaultTimestampHeader))
	signature := strings.TrimSpace(r.Header.Get(connectors.DefaultSignatureHeader))
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return connectors.ErrInvalidTimestamp
	}
	now := time.Now().UTC()
	stamp := time.Unix(seconds, 0)
	if delta := now.Sub(stamp); delta > connectors.DefaultTolerance || delta < -connectors.DefaultTolerance {
		return connectors.ErrStaleTimestamp
	}
	if after, ok := strings.CutPrefix(signature, "sha256="); ok {
		signature = after
	}
	provided, err := hex.DecodeString(signature)
	if err != nil || len(provided) != sha256.Size {
		return connectors.ErrInvalidSignature
	}

	canonical := canonicalStatusPayload(r.Method, sourceSystem, eventID, tenantID, companyID)
	parsedCompanyID, err := uuid.Parse(companyID)
	if err != nil || parsedCompanyID == uuid.Nil {
		return connectors.ErrInvalidSignature
	}
	candidates, err := statusSecretCandidates(r.Context(), secrets, sourceSystem, tenantID, parsedCompanyID)
	if err != nil {
		return err
	}
	valid := 0
	for _, candidate := range candidates {
		valid |= verifyStatusHMAC(candidate.Current, timestamp, canonical, provided)
		if len(candidate.Previous) > 0 && now.Before(candidate.GraceUntil) {
			valid |= verifyStatusHMAC(candidate.Previous, timestamp, canonical, provided)
		}
	}
	if valid != 1 {
		return connectors.ErrInvalidSignature
	}
	return nil
}

func canonicalStatusPayload(method, sourceSystem, eventID, tenantID, companyID string) []byte {
	// Deterministic payload bound to the exact scoped status query.
	return []byte(strings.ToUpper(strings.TrimSpace(method)) + "\n" +
		"/v1/inbound/" + sourceSystem + "/events/" + eventID + "\n" +
		"tenant_id=" + tenantID + "&company_id=" + companyID)
}

type statusScopedSecretProvider interface {
	StatusSecretCandidates(context.Context, string, string, uuid.UUID) ([]connectors.SecretCandidate, error)
}

func statusSecretCandidates(ctx context.Context, secrets connectors.SecretProvider, sourceSystem, tenantID string, companyID uuid.UUID) ([]connectors.SecretCandidate, error) {
	if scoped, ok := secrets.(statusScopedSecretProvider); ok {
		return scoped.StatusSecretCandidates(ctx, sourceSystem, tenantID, companyID)
	}
	// Status queries must never fall back to source-system-wide credentials: the
	// secret must be bound to this exact active tenant/company connector record.
	return nil, connectors.ErrUnknownConnector
}

func verifyStatusHMAC(secret []byte, timestamp string, canonical, provided []byte) int {
	if len(secret) == 0 {
		return 0
	}
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(timestamp))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(canonical)
	return subtle.ConstantTimeCompare(mac.Sum(nil), provided)
}
