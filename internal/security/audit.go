package security

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

var ErrInvalidAuditRecord = errors.New("security: invalid audit record")

var auditDetailAllowlist = map[string]struct{}{
	"event_id": {}, "run_id": {}, "item_id": {}, "status": {},
	"discrepancy_type": {}, "result": {}, "reason_code": {},
}

type AuditRecord struct {
	ID            uuid.UUID
	ActorID       string
	ActorRole     Role
	TenantID      string
	CompanyID     *uuid.UUID
	Action        string
	TargetType    string
	TargetID      string
	Reason        string
	CorrelationID string
	BeforeState   json.RawMessage
	AfterState    json.RawMessage
	Details       map[string]string
	OccurredAt    time.Time
}

type AuditLogStore interface {
	Append(context.Context, AuditRecord) error
}

func (r AuditRecord) Validate() error {
	if r.ID == uuid.Nil || strings.TrimSpace(r.ActorID) == "" || r.ActorRole == "" ||
		strings.TrimSpace(r.TenantID) == "" || strings.TrimSpace(r.Action) == "" ||
		strings.TrimSpace(r.TargetType) == "" || strings.TrimSpace(r.TargetID) == "" {
		return ErrInvalidAuditRecord
	}
	if r.CompanyID != nil && *r.CompanyID == uuid.Nil {
		return ErrInvalidAuditRecord
	}
	for key, value := range r.Details {
		if _, ok := auditDetailAllowlist[key]; !ok || strings.TrimSpace(value) == "" {
			return ErrInvalidAuditRecord
		}
	}
	for _, state := range []json.RawMessage{r.BeforeState, r.AfterState} {
		if len(state) > 0 && !json.Valid(state) {
			return ErrInvalidAuditRecord
		}
	}
	return nil
}

func SafeAuditDetails(values map[string]string) map[string]string {
	result := make(map[string]string)
	redactor := LogRedactor{}
	for key, value := range values {
		if _, allowed := auditDetailAllowlist[key]; allowed && strings.TrimSpace(value) != "" {
			result[key] = redactor.Redact(value)
		}
	}
	return result
}
