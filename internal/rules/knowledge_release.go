package rules

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// KnowledgeRelease pins the five dictionary versions that govern an event.
type KnowledgeRelease struct {
	ID          uuid.UUID
	ReleaseCode string

	EventDictionaryVersion   string
	DataDictionaryVersion    string
	FinancialRulesVersion    string
	AccountingMappingVersion string
	ContractSchemaVersion    string

	ScopeType ScopeType
	TenantID  string
	CompanyID uuid.UUID

	EffectiveFrom time.Time
	EffectiveTo   *time.Time
	IsActive      bool
}

// Validate checks that the release can supply every pinned version.
func (r KnowledgeRelease) Validate() error {
	if r.ID == uuid.Nil {
		return fmt.Errorf("%w: id is required", ErrInvalidKnowledgeRelease)
	}
	required := map[string]string{
		"release_code":               r.ReleaseCode,
		"event_dictionary_version":   r.EventDictionaryVersion,
		"data_dictionary_version":    r.DataDictionaryVersion,
		"financial_rules_version":    r.FinancialRulesVersion,
		"accounting_mapping_version": r.AccountingMappingVersion,
		"contract_schema_version":    r.ContractSchemaVersion,
	}
	for field, value := range required {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%w: %s is required", ErrInvalidKnowledgeRelease, field)
		}
	}
	if !r.ScopeType.Valid() {
		return fmt.Errorf("%w: scope type %q", ErrInvalidKnowledgeRelease, r.ScopeType)
	}
	switch r.ScopeType {
	case ScopeGlobal:
		if r.TenantID != "" || r.CompanyID != uuid.Nil {
			return fmt.Errorf("%w: GLOBAL release must not carry tenant or company", ErrInvalidKnowledgeRelease)
		}
	case ScopeTenant:
		if r.TenantID == "" || r.CompanyID != uuid.Nil {
			return fmt.Errorf("%w: TENANT release requires tenant only", ErrInvalidKnowledgeRelease)
		}
	case ScopeCompany:
		if r.TenantID == "" || r.CompanyID == uuid.Nil {
			return fmt.Errorf("%w: COMPANY release requires tenant and company", ErrInvalidKnowledgeRelease)
		}
	}
	if r.EffectiveFrom.IsZero() {
		return fmt.Errorf("%w: effective_from is required", ErrInvalidKnowledgeRelease)
	}
	if r.EffectiveTo != nil && !r.EffectiveTo.After(r.EffectiveFrom) {
		return fmt.Errorf("%w: effective_to must be after effective_from", ErrInvalidKnowledgeRelease)
	}
	return nil
}

// AppliesTo reports whether the release scope covers the supplied event.
func (r KnowledgeRelease) AppliesTo(scope Scope) bool {
	switch r.ScopeType {
	case ScopeCompany:
		return r.TenantID == scope.TenantID && scope.CompanyID != uuid.Nil && r.CompanyID == scope.CompanyID
	case ScopeTenant:
		return r.TenantID == scope.TenantID && r.CompanyID == uuid.Nil
	case ScopeGlobal:
		return r.TenantID == "" && r.CompanyID == uuid.Nil
	default:
		return false
	}
}
