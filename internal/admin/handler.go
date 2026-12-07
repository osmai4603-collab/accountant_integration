package admin

import (
	"context"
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
	Convoy               ConvoyUnblocker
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
	service *Service
	deps    Dependencies
}

func NewHandler(deps Dependencies) (*Handler, error) {
	svc, err := NewService(deps)
	if err != nil {
		return nil, err
	}
	return &Handler{service: svc, deps: deps}, nil
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.Handle("GET /admin/v1/events", h.deps.Verifier.Middleware(http.HandlerFunc(h.listEvents)))
	mux.Handle("POST /admin/v1/events/{id}/replay", h.deps.Verifier.Middleware(http.HandlerFunc(h.replay)))
	mux.Handle("POST /admin/v1/events/{id}/bypass-convoy", h.deps.Verifier.Middleware(http.HandlerFunc(h.bypassConvoy)))
	mux.Handle("POST /admin/v1/reconciliation/runs", h.deps.Verifier.Middleware(http.HandlerFunc(h.createReconciliation)))
	mux.Handle("POST /admin/v1/reconciliation/items/{id}/resolve", h.deps.Verifier.Middleware(http.HandlerFunc(h.resolveDiscrepancy)))
	if h.deps.UFIS != nil {
		registerUFISAdminRoutes(mux, h.deps.Verifier, h)
	}
	if h.deps.Connectors != nil {
		registerConnectorAdminRoutes(mux, h.deps.Verifier, h)
	}
}
