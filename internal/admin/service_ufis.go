package admin

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
)

func (s *Service) ListUFISVersions(ctx context.Context, principal security.ActorPrincipal, correlationID string, kind UFISKind) ([]UFISVersion, error) {
	correlationID = normalizeCorrelationID(correlationID)
	if err := s.requireRole(ctx, principal, correlationID, "UFIS_VERSIONS_LISTED", string(kind), security.RoleReadOnlyAudit, security.RoleReplayOperator, security.RoleConfigAdmin); err != nil {
		return nil, err
	}
	versions, err := s.deps.UFIS.ListVersions(ctx, principal.TenantID, principal.CompanyIDs, kind)
	if err != nil {
		return nil, serviceErr(ErrUnavailable, "UFIS_QUERY_FAILED")
	}
	if err := s.auditUFIS(ctx, principal, correlationID, "UFIS_VERSIONS_LISTED", string(kind), "", nil, nil); err != nil {
		return nil, err
	}
	return versions, nil
}

func (s *Service) CreateUFISDraft(ctx context.Context, principal security.ActorPrincipal, correlationID string, kind UFISKind, definition json.RawMessage, reason string, supersedes *uuid.UUID) (UFISVersion, error) {
	correlationID = normalizeCorrelationID(correlationID)
	if err := s.requireRole(ctx, principal, correlationID, "UFIS_DRAFT_CREATED", string(kind), security.RoleConfigAdmin); err != nil {
		return UFISVersion{}, err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || len(reason) > 500 {
		return UFISVersion{}, serviceErr(ErrInvalidRequest, "REASON_REQUIRED")
	}
	if err := validateDefinitionStrict(kind, definition); err != nil {
		return UFISVersion{}, serviceErr(ErrInvalidRequest, "INVALID_UFIS_DEFINITION")
	}
	if err := s.requireUFISDefinitionScope(principal, kind, definition); err != nil {
		if auditErr := s.auditDenied(ctx, principal, correlationID, "UFIS_DRAFT_CREATED", string(kind)); auditErr != nil {
			return UFISVersion{}, auditErr
		}
		return UFISVersion{}, serviceErr(ErrForbidden, "FORBIDDEN")
	}
	if err := s.auditUFIS(ctx, principal, correlationID, "UFIS_DRAFT_CREATED", string(kind), reason, nil, definition); err != nil {
		return UFISVersion{}, err
	}
	version, err := s.deps.UFIS.CreateDraft(ctx, kind, definition, principal.ActorID, string(security.RoleConfigAdmin), reason, supersedes)
	if err != nil {
		return UFISVersion{}, mapUFISError(err)
	}
	afterJSON, _ := json.Marshal(version)
	if err := s.auditUFIS(ctx, principal, correlationID, "UFIS_DRAFT_CREATED_COMPLETED", version.ID.String(), reason, nil, afterJSON); err != nil {
		return UFISVersion{}, err
	}
	return version, nil
}

func (s *Service) TransitionUFISVersion(ctx context.Context, principal security.ActorPrincipal, correlationID string, kind UFISKind, id uuid.UUID, action, auditAction, reason string) (UFISVersion, error) {
	correlationID = normalizeCorrelationID(correlationID)
	if err := s.requireRole(ctx, principal, correlationID, auditAction, id.String(), security.RoleConfigAdmin); err != nil {
		return UFISVersion{}, err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || len(reason) > 500 {
		return UFISVersion{}, serviceErr(ErrInvalidRequest, "REASON_REQUIRED")
	}
	before, err := s.deps.UFIS.GetVersion(ctx, principal.TenantID, principal.CompanyIDs, kind, id)
	if err != nil {
		return UFISVersion{}, mapUFISError(err)
	}
	beforeJSON, _ := json.Marshal(before)
	if err := s.auditUFIS(ctx, principal, correlationID, auditAction, id.String(), reason, beforeJSON, nil); err != nil {
		return UFISVersion{}, err
	}
	after, err := s.deps.UFIS.Transition(ctx, principal.TenantID, principal.CompanyIDs, kind, id, action, principal.ActorID, string(security.RoleConfigAdmin), reason)
	if err != nil {
		return UFISVersion{}, mapUFISError(err)
	}
	afterJSON, _ := json.Marshal(after)
	if err := s.auditUFIS(ctx, principal, correlationID, auditAction+"_COMPLETED", id.String(), reason, beforeJSON, afterJSON); err != nil {
		return UFISVersion{}, err
	}
	return after, nil
}

func (s *Service) SupersedeUFISVersion(ctx context.Context, principal security.ActorPrincipal, correlationID string, kind UFISKind, id uuid.UUID, definition json.RawMessage, reason string) (UFISVersion, error) {
	correlationID = normalizeCorrelationID(correlationID)
	if err := s.requireRole(ctx, principal, correlationID, "UFIS_VERSION_SUPERSEDED", id.String(), security.RoleConfigAdmin); err != nil {
		return UFISVersion{}, err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || len(reason) > 500 || validateDefinitionStrict(kind, definition) != nil {
		return UFISVersion{}, serviceErr(ErrInvalidRequest, "INVALID_UFIS_DEFINITION_OR_REASON")
	}
	parent, err := s.deps.UFIS.GetVersion(ctx, principal.TenantID, principal.CompanyIDs, kind, id)
	if err != nil {
		return UFISVersion{}, mapUFISError(err)
	}
	if parent.Status != "PUBLISHED" && parent.Status != "SUSPENDED" {
		return UFISVersion{}, serviceErr(ErrConflict, "UFIS_VERSION_NOT_PUBLISHED")
	}
	if err := s.requireUFISDefinitionScope(principal, kind, definition); err != nil {
		return UFISVersion{}, serviceErr(ErrForbidden, "FORBIDDEN")
	}
	if !sameDefinitionScope(parent.Definition, kind, definition) {
		return UFISVersion{}, serviceErr(ErrInvalidRequest, "SUPERSEDE_SCOPE_MISMATCH")
	}
	beforeJSON, _ := json.Marshal(parent)
	if err := s.auditUFIS(ctx, principal, correlationID, "UFIS_VERSION_SUPERSEDED", id.String(), reason, beforeJSON, definition); err != nil {
		return UFISVersion{}, err
	}
	version, err := s.deps.UFIS.CreateDraft(ctx, kind, definition, principal.ActorID, string(security.RoleConfigAdmin), reason, &id)
	if err != nil {
		return UFISVersion{}, mapUFISError(err)
	}
	afterJSON, _ := json.Marshal(version)
	if err := s.auditUFIS(ctx, principal, correlationID, "UFIS_VERSION_SUPERSEDED_COMPLETED", version.ID.String(), reason, beforeJSON, afterJSON); err != nil {
		return UFISVersion{}, err
	}
	return version, nil
}

func (s *Service) RepublishUFISVersion(ctx context.Context, principal security.ActorPrincipal, correlationID string, kind UFISKind, id uuid.UUID, versionName string, effectiveFrom time.Time, effectiveTo *time.Time, reason string) (UFISVersion, error) {
	correlationID = normalizeCorrelationID(correlationID)
	if err := s.requireRole(ctx, principal, correlationID, "UFIS_VERSION_REPUBLISHED", id.String(), security.RoleConfigAdmin); err != nil {
		return UFISVersion{}, err
	}
	versionName = strings.TrimSpace(versionName)
	reason = strings.TrimSpace(reason)
	if versionName == "" || reason == "" || len(reason) > 500 || effectiveFrom.IsZero() || (effectiveTo != nil && !effectiveTo.After(effectiveFrom)) {
		return UFISVersion{}, serviceErr(ErrInvalidRequest, "INVALID_REPUBLISH_REQUEST")
	}
	old, err := s.deps.UFIS.GetVersion(ctx, principal.TenantID, principal.CompanyIDs, kind, id)
	if err != nil {
		return UFISVersion{}, mapUFISError(err)
	}
	if old.Status != "PUBLISHED" && old.Status != "SUSPENDED" && old.Status != "RETIRED" {
		return UFISVersion{}, serviceErr(ErrConflict, "UFIS_VERSION_NOT_REPUBLISHABLE")
	}
	definition, err := cloneUFISDefinition(kind, old.Definition, versionName, effectiveFrom, effectiveTo)
	if err != nil {
		return UFISVersion{}, serviceErr(ErrUnavailable, "UFIS_VERSION_INVALID")
	}
	if err := s.auditUFIS(ctx, principal, correlationID, "UFIS_VERSION_REPUBLISHED", id.String(), reason, old.Definition, definition); err != nil {
		return UFISVersion{}, err
	}
	version, err := s.deps.UFIS.CreateDraft(ctx, kind, definition, principal.ActorID, string(security.RoleConfigAdmin), reason, &id)
	if err != nil {
		return UFISVersion{}, mapUFISError(err)
	}
	afterJSON, _ := json.Marshal(version)
	if err := s.auditUFIS(ctx, principal, correlationID, "UFIS_VERSION_REPUBLISHED_COMPLETED", version.ID.String(), reason, old.Definition, afterJSON); err != nil {
		return UFISVersion{}, err
	}
	return version, nil
}

func (s *Service) requireUFISDefinitionScope(principal security.ActorPrincipal, kind UFISKind, raw json.RawMessage) error {
	var scope UFISScope
	if kind == UFISRule {
		var definition FinancialRuleDefinition
		if json.Unmarshal(raw, &definition) != nil {
			return ErrInvalidUFISDefinition
		}
		scope = definition.Scope
	} else {
		var definition AccountingMappingDefinition
		if json.Unmarshal(raw, &definition) != nil {
			return ErrInvalidUFISDefinition
		}
		scope = definition.Scope
	}
	switch scope.Type {
	case "GLOBAL":
		return nil
	case "TENANT":
		if scope.TenantID != principal.TenantID {
			return security.ErrForbidden
		}
		return nil
	case "COMPANY":
		return s.tenant.RequireCompany(principal, scope.TenantID, *scope.CompanyID)
	default:
		return ErrInvalidUFISDefinition
	}
}

func (s *Service) auditUFIS(ctx context.Context, principal security.ActorPrincipal, correlationID, action, target, reason string, before, after json.RawMessage) error {
	role := security.Role("unknown")
	if len(principal.Roles) > 0 {
		role = principal.Roles[0]
	}
	record := security.AuditRecord{ID: uuid.New(), ActorID: principal.ActorID, ActorRole: role, TenantID: principal.TenantID,
		Action: action, TargetType: "ufis_version", TargetID: target, Reason: security.LogRedactor{}.Redact(strings.TrimSpace(reason)), CorrelationID: correlationID,
		BeforeState: before, AfterState: after, OccurredAt: time.Now().UTC()}
	if record.TargetID == "" {
		record.TargetID = string(action)
	}
	if err := s.deps.Audit.Append(ctx, record); err != nil {
		return serviceErr(ErrAuditUnavailable, "AUDIT_UNAVAILABLE")
	}
	return nil
}

func mapUFISError(err error) error {
	switch {
	case errors.Is(err, ErrUFISVersionNotFound):
		return serviceErr(ErrNotFound, "UFIS_VERSION_NOT_FOUND")
	case errors.Is(err, ErrUFISStateConflict):
		return serviceErr(ErrConflict, "UFIS_STATE_CONFLICT")
	case errors.Is(err, ErrInvalidUFISDefinition):
		return serviceErr(ErrInvalidRequest, "INVALID_UFIS_DEFINITION")
	default:
		return serviceErr(ErrUnavailable, "UFIS_OPERATION_FAILED")
	}
}
