// Package statushttp serves the worker's internal read-only engine status
// endpoint. cmd/admin consumes it through internal/engine/statusclient, which
// keeps the Control Plane isolated from engine storage and database credentials.
package statushttp

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
)

// NewHandler returns an authenticated GET handler for one engine status lookup.
// Requests must present "Authorization: Bearer <token>" matching token.
func NewHandler(reader port.EngineStatusReader, token string) (http.Handler, error) {
	if reader == nil {
		return nil, errors.New("statushttp: engine status reader is required")
	}
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("statushttp: engine status auth token is required")
	}
	expected := sha256.Sum256([]byte(token))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		provided := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		actual := sha256.Sum256([]byte(provided))
		if provided == "" || subtle.ConstantTimeCompare(actual[:], expected[:]) != 1 {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		companyID, err := uuid.Parse(strings.TrimSpace(r.URL.Query().Get("company_id")))
		if err != nil || companyID == uuid.Nil {
			writeError(w, http.StatusBadRequest, "invalid_company_id")
			return
		}
		idempotencyKey := strings.TrimSpace(r.URL.Query().Get("idempotency_key"))
		if idempotencyKey == "" {
			writeError(w, http.StatusBadRequest, "missing_idempotency_key")
			return
		}
		sourceSystem := strings.TrimSpace(r.URL.Query().Get("source_system"))

		result, err := reader.GetStatus(r.Context(), companyID, sourceSystem, idempotencyKey)
		if errors.Is(err, port.ErrStatusNotFound) {
			writeError(w, http.StatusNotFound, "not_found")
			return
		}
		if err != nil {
			writeError(w, http.StatusBadGateway, "status_lookup_failed")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(struct {
			Status       port.SubmissionStatus `json:"status"`
			EntryID      string                `json:"entry_id,omitempty"`
			FailureClass string                `json:"failure_class,omitempty"`
			FailureCode  string                `json:"failure_code,omitempty"`
			Message      string                `json:"message,omitempty"`
		}{
			Status:       result.Status,
			EntryID:      result.EntryID,
			FailureClass: result.FailureClass,
			FailureCode:  result.FailureCode,
			Message:      result.Message,
		})
	}), nil
}

func writeError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(struct {
		Error string `json:"error"`
	}{Error: code})
}
