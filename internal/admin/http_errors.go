package admin

import (
	"errors"
	"net/http"

	"github.com/osmai4603-collab/accountant_integration/internal/security"
)

func writeServiceError(w http.ResponseWriter, err error) {
	var se *ServiceError
	if errors.As(err, &se) {
		switch {
		case errors.Is(se.Err, ErrInvalidRequest):
			writeError(w, http.StatusBadRequest, se.Code)
		case errors.Is(se.Err, ErrForbidden), errors.Is(se.Err, security.ErrForbidden):
			writeError(w, http.StatusForbidden, "FORBIDDEN")
		case errors.Is(se.Err, ErrUnauthenticated):
			writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED")
		case errors.Is(se.Err, ErrNotFound):
			writeError(w, http.StatusNotFound, se.Code)
		case errors.Is(se.Err, ErrConflict):
			writeError(w, http.StatusConflict, se.Code)
		case errors.Is(se.Err, ErrAuditUnavailable):
			writeError(w, http.StatusServiceUnavailable, "AUDIT_UNAVAILABLE")
		default:
			status := http.StatusServiceUnavailable
			if se.Code == "ADMIN_QUERY_FAILED" {
				status = http.StatusInternalServerError
			}
			writeError(w, status, se.Code)
		}
		return
	}
	if errors.Is(err, security.ErrForbidden) {
		writeError(w, http.StatusForbidden, "FORBIDDEN")
		return
	}
	writeError(w, http.StatusServiceUnavailable, "INTERNAL_ERROR")
}
