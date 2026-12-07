package admin

import (
	"encoding/json"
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
	p, ok := principal(w, r)
	if !ok {
		return
	}
	versions, err := h.service.ListUFISVersions(r.Context(), p, correlationID(r), kind)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": versions})
}

func (h *Handler) createUFISDraft(w http.ResponseWriter, r *http.Request, kind UFISKind, supersedes *uuid.UUID) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	var body struct {
		Reason     string          `json:"reason"`
		Definition json.RawMessage `json:"definition"`
	}
	if !decode(w, r, &body) {
		return
	}
	version, err := h.service.CreateUFISDraft(r.Context(), p, correlationID(r), kind, body.Definition, body.Reason, supersedes)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, version)
}

func (h *Handler) publishUFISVersion(w http.ResponseWriter, r *http.Request) {
	h.transitionUFISVersionHTTP(w, r, "PUBLISH", "UFIS_VERSION_PUBLISHED")
}
func (h *Handler) suspendUFISVersion(w http.ResponseWriter, r *http.Request) {
	h.transitionUFISVersionHTTP(w, r, "SUSPEND", "UFIS_VERSION_SUSPENDED")
}
func (h *Handler) resumeUFISVersion(w http.ResponseWriter, r *http.Request) {
	h.transitionUFISVersionHTTP(w, r, "RESUME", "UFIS_VERSION_RESUMED")
}
func (h *Handler) retireUFISVersion(w http.ResponseWriter, r *http.Request) {
	h.transitionUFISVersionHTTP(w, r, "RETIRE", "UFIS_VERSION_RETIRED")
}

func (h *Handler) transitionUFISVersionHTTP(w http.ResponseWriter, r *http.Request, action, auditAction string) {
	p, ok := principal(w, r)
	if !ok {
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
	after, err := h.service.TransitionUFISVersion(r.Context(), p, correlationID(r), kind, id, action, auditAction, body.Reason)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, after)
}

func (h *Handler) supersedeUFISVersion(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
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
	version, err := h.service.SupersedeUFISVersion(r.Context(), p, correlationID(r), kind, id, body.Definition, body.Reason)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, version)
}

func (h *Handler) republishUFISVersion(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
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
	version, err := h.service.RepublishUFISVersion(r.Context(), p, correlationID(r), kind, id, strings.TrimSpace(body.Version), body.EffectiveFrom, body.EffectiveTo, body.Reason)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, version)
}
