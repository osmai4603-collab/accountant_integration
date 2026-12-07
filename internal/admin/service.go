package admin

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/reconciliation"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
)

var (
	ErrInvalidRequest   = errors.New("admin: invalid request")
	ErrAuditUnavailable = errors.New("admin: audit unavailable")
	ErrNotFound         = errors.New("admin: not found")
	ErrConflict         = errors.New("admin: conflict")
	ErrUnavailable      = errors.New("admin: unavailable")
	ErrForbidden        = errors.New("admin: forbidden")
	ErrUnauthenticated  = errors.New("admin: unauthenticated")
)

// ServiceError carries an application error plus a stable code for transport mapping.
type ServiceError struct {
	Err  error
	Code string
}

func (e *ServiceError) Error() string {
	if e == nil || e.Err == nil {
		return ""
	}
	return e.Err.Error()
}

func (e *ServiceError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func serviceErr(err error, code string) error {
	return &ServiceError{Err: err, Code: code}
}

// Service contains admin application use-cases without net/http concerns.
type Service struct {
	deps         Dependencies
	authorizer   security.Authorizer
	tenant       security.TenantGuard
	cursorSecret []byte
}

func NewService(deps Dependencies) (*Service, error) {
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
	return &Service{deps: deps, cursorSecret: cursorSecret}, nil
}

func (s *Service) auditDenied(ctx context.Context, principal security.ActorPrincipal, correlationID, action, requestedTarget string) error {
	role := security.Role("unknown")
	if len(principal.Roles) > 0 {
		role = principal.Roles[0]
	}
	targetID := strings.TrimSpace(requestedTarget)
	if targetID == "" || len(targetID) > 120 {
		targetID = "unscoped"
	}
	if err := s.deps.Audit.Append(ctx, security.AuditRecord{
		ID: uuid.New(), ActorID: principal.ActorID, ActorRole: role,
		TenantID: principal.TenantID, Action: "AUTHORIZATION_DENIED",
		TargetType: "admin_action", TargetID: action + ":" + targetID,
		Reason: "role or tenant scope denied", CorrelationID: correlationID,
		Details: map[string]string{"result": "denied"}, OccurredAt: time.Now().UTC(),
	}); err != nil {
		return serviceErr(ErrAuditUnavailable, "AUDIT_UNAVAILABLE")
	}
	return nil
}

func (s *Service) audit(ctx context.Context, principal security.ActorPrincipal, correlationID string,
	companyID uuid.UUID, action, targetType, targetID, reason string, details map[string]string,
	states ...json.RawMessage) error {
	var before, after json.RawMessage
	if len(states) > 0 {
		before = states[0]
	}
	if len(states) > 1 {
		after = states[1]
	}
	role := security.Role("unknown")
	if len(principal.Roles) > 0 {
		role = principal.Roles[0]
	}
	reason = security.LogRedactor{}.Redact(strings.TrimSpace(reason))
	if len(reason) > 500 {
		reason = reason[:500]
	}
	record := security.AuditRecord{ID: uuid.New(), ActorID: principal.ActorID, ActorRole: role,
		TenantID: principal.TenantID, CompanyID: &companyID, Action: action,
		TargetType: targetType, TargetID: targetID, Reason: reason,
		CorrelationID: correlationID, BeforeState: before, AfterState: after,
		Details: security.SafeAuditDetails(details), OccurredAt: time.Now().UTC()}
	if err := s.deps.Audit.Append(ctx, record); err != nil {
		return serviceErr(ErrAuditUnavailable, "AUDIT_UNAVAILABLE")
	}
	return nil
}

func (s *Service) requireCompany(ctx context.Context, principal security.ActorPrincipal, correlationID, action string, companyID uuid.UUID) error {
	if err := s.tenant.RequireCompany(principal, principal.TenantID, companyID); err != nil {
		if auditErr := s.auditDenied(ctx, principal, correlationID, action, companyID.String()); auditErr != nil {
			return auditErr
		}
		return serviceErr(ErrForbidden, "FORBIDDEN")
	}
	return nil
}

func (s *Service) requireRole(ctx context.Context, principal security.ActorPrincipal, correlationID, action, target string, roles ...security.Role) error {
	if err := s.authorizer.Require(principal, roles...); err != nil {
		if auditErr := s.auditDenied(ctx, principal, correlationID, action, target); auditErr != nil {
			return auditErr
		}
		if errors.Is(err, security.ErrForbidden) {
			return serviceErr(ErrForbidden, "FORBIDDEN")
		}
		return serviceErr(ErrUnauthenticated, "UNAUTHENTICATED")
	}
	return nil
}

func normalizeCorrelationID(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 100 {
		return uuid.NewString()
	}
	for _, char := range value {
		if !((char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '-' || char == '_') {
			return uuid.NewString()
		}
	}
	if value == "" {
		return uuid.NewString()
	}
	return value
}

// --- Reconciliation / discrepancies ---

type CreateReconciliationRequest struct {
	CompanyID    uuid.UUID
	SourceSystem string
	LedgerID     string
	PeriodStart  time.Time
	PeriodEnd    time.Time
	Currency     string
	Source       []reconciliation.SourceRecord
}

type CreateReconciliationResult struct {
	RunID            uuid.UUID `json:"run_id"`
	SourceCount      int       `json:"source_count"`
	IntegrationCount int       `json:"integration_count"`
	PostedCount      int       `json:"posted_count"`
	Discrepancies    int       `json:"discrepancies"`
}

func (s *Service) CreateReconciliation(ctx context.Context, principal security.ActorPrincipal, correlationID string, req CreateReconciliationRequest) (CreateReconciliationResult, error) {
	correlationID = normalizeCorrelationID(correlationID)
	if err := s.requireRole(ctx, principal, correlationID, "RECONCILIATION_RUN_REQUESTED", "reconciliation_run", security.RoleConfigAdmin); err != nil {
		return CreateReconciliationResult{}, err
	}
	if err := s.requireCompany(ctx, principal, correlationID, "RECONCILIATION_RUN_REQUESTED", req.CompanyID); err != nil {
		return CreateReconciliationResult{}, err
	}
	runID := uuid.New()
	request := reconciliation.RunRequest{RunID: runID, TenantID: principal.TenantID,
		CompanyID: req.CompanyID, SourceSystem: req.SourceSystem, LedgerID: req.LedgerID,
		PeriodStart: req.PeriodStart, PeriodEnd: req.PeriodEnd, Currency: req.Currency, Source: req.Source}
	if err := request.Validate(); err != nil {
		return CreateReconciliationResult{}, serviceErr(ErrInvalidRequest, "INVALID_RECONCILIATION_REQUEST")
	}
	if err := s.audit(ctx, principal, correlationID, req.CompanyID, "RECONCILIATION_RUN_REQUESTED", "reconciliation_run", runID.String(), "",
		map[string]string{"run_id": runID.String(), "result": "requested"}); err != nil {
		return CreateReconciliationResult{}, err
	}
	run, err := s.deps.Reconciliation.Run(ctx, request)
	if err != nil {
		return CreateReconciliationResult{}, serviceErr(ErrUnavailable, "RECONCILIATION_FAILED")
	}
	return CreateReconciliationResult{RunID: run.ID, SourceCount: run.SourceCount, IntegrationCount: run.IntegrationCount, PostedCount: run.PostedCount, Discrepancies: len(run.Discrepancies)}, nil
}

type ResolveDiscrepancyRequest struct {
	CompanyID uuid.UUID
	ItemID    uuid.UUID
	Reason    string
	Evidence  string
}

func (s *Service) ResolveDiscrepancy(ctx context.Context, principal security.ActorPrincipal, correlationID string, req ResolveDiscrepancyRequest) error {
	correlationID = normalizeCorrelationID(correlationID)
	if err := s.requireRole(ctx, principal, correlationID, "DISCREPANCY_RESOLUTION_REQUESTED", req.ItemID.String(), security.RoleConfigAdmin); err != nil {
		return err
	}
	if err := s.requireCompany(ctx, principal, correlationID, "DISCREPANCY_RESOLUTION_REQUESTED", req.CompanyID); err != nil {
		return err
	}
	if err := (reconciliation.RunRequest{}).ValidateResolution(principal.ActorID, req.Reason, req.Evidence); err != nil {
		return serviceErr(ErrInvalidRequest, "RESOLUTION_EVIDENCE_REQUIRED")
	}
	if err := s.audit(ctx, principal, correlationID, req.CompanyID, "DISCREPANCY_RESOLUTION_REQUESTED", "reconciliation_item", req.ItemID.String(),
		req.Reason, map[string]string{"item_id": req.ItemID.String()}); err != nil {
		return err
	}
	if err := s.deps.Discrepancies.ResolveDiscrepancy(ctx, principal.TenantID, req.CompanyID, req.ItemID, principal.ActorID, req.Reason, req.Evidence); err != nil {
		if errors.Is(err, reconciliation.ErrDiscrepancyNotFound) {
			return serviceErr(ErrNotFound, "DISCREPANCY_NOT_FOUND")
		}
		return serviceErr(ErrUnavailable, "DISCREPANCY_RESOLUTION_FAILED")
	}
	return nil
}
