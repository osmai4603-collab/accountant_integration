package admin

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

func (h *Handler) listEvents(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	companyID, err := uuid.Parse(strings.TrimSpace(r.URL.Query().Get("company_id")))
	if err != nil {
		writeError(w, http.StatusBadRequest, "COMPANY_SCOPE_REQUIRED")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	from, err := parseEventTime(r.URL.Query().Get("from"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_TIME_RANGE")
		return
	}
	to, err := parseEventTime(r.URL.Query().Get("to"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_TIME_RANGE")
		return
	}
	resp, err := h.service.ListEvents(r.Context(), p, correlationID(r), ListEventsRequest{
		CompanyID: companyID,
		Status:    strings.TrimSpace(r.URL.Query().Get("status")),
		From:      from,
		To:        to,
		Cursor:    strings.TrimSpace(r.URL.Query().Get("cursor")),
		Limit:     limit,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func parseEventTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, err
	}
	return parsed.UTC(), nil
}

func (h *Handler) replay(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	companyID, err := uuid.Parse(strings.TrimSpace(r.URL.Query().Get("company_id")))
	if err != nil {
		writeError(w, http.StatusBadRequest, "COMPANY_SCOPE_REQUIRED")
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if !decode(w, r, &body) {
		return
	}
	eventID := strings.TrimSpace(r.PathValue("id"))
	if err := h.service.ReplayEvent(r.Context(), p, correlationID(r), ReplayEventRequest{
		CompanyID: companyID, EventID: eventID, Reason: body.Reason,
	}); err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"event_id": eventID, "status": "replay_accepted"})
}

func (h *Handler) bypassConvoy(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	companyID, err := uuid.Parse(strings.TrimSpace(r.URL.Query().Get("company_id")))
	if err != nil {
		writeError(w, http.StatusBadRequest, "COMPANY_SCOPE_REQUIRED")
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if !decode(w, r, &body) {
		return
	}
	eventID := strings.TrimSpace(r.PathValue("id"))
	if err := h.service.BypassConvoyBlock(r.Context(), p, correlationID(r), BypassConvoyRequest{
		CompanyID: companyID, EventID: eventID, Reason: body.Reason,
	}); err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"event_id": eventID, "status": "convoy_bypass_accepted"})
}
