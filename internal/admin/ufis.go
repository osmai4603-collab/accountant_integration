package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/mapping"
	"github.com/osmai4603-collab/accountant_integration/internal/rules"
)

type UFISKind string

const (
	UFISRule    UFISKind = "RULE"
	UFISMapping UFISKind = "MAPPING"
)

type UFISScope struct {
	Type      string     `json:"scope_type"`
	TenantID  string     `json:"tenant_id,omitempty"`
	CompanyID *uuid.UUID `json:"company_id,omitempty"`
}

type FinancialRuleDefinition struct {
	RuleID               string          `json:"rule_id"`
	Version              string          `json:"version"`
	NameAr               string          `json:"name_ar"`
	Description          string          `json:"description"`
	EventCode            string          `json:"event_code"`
	EligibilityPredicate json.RawMessage `json:"eligibility_predicate"`
	RecognitionBasis     string          `json:"recognition_basis"`
	MeasurementBasis     string          `json:"measurement_basis"`
	ReasonCode           string          `json:"reason_code"`
	Outcome              string          `json:"outcome"`
	ReversalPolicy       string          `json:"reversal_policy"`
	Scope                UFISScope       `json:"scope"`
	KnowledgeReleaseID   *uuid.UUID      `json:"knowledge_release_id,omitempty"`
	EffectiveFrom        time.Time       `json:"effective_from"`
	EffectiveTo          *time.Time      `json:"effective_to,omitempty"`
}

type AccountingMappingDefinition struct {
	MappingID          string          `json:"mapping_id"`
	Version            string          `json:"version"`
	FinancialEventCode string          `json:"financial_event_code"`
	NameAr             string          `json:"name_ar"`
	Description        string          `json:"description"`
	JournalTemplate    json.RawMessage `json:"journal_template"`
	FunctionalCurrency string          `json:"functional_currency"`
	ExchangeRateSource string          `json:"exchange_rate_source,omitempty"`
	Scope              UFISScope       `json:"scope"`
	KnowledgeReleaseID *uuid.UUID      `json:"knowledge_release_id,omitempty"`
	EffectiveFrom      time.Time       `json:"effective_from"`
	EffectiveTo        *time.Time      `json:"effective_to,omitempty"`
}

type UFISVersion struct {
	Kind         UFISKind        `json:"kind"`
	ID           uuid.UUID       `json:"id"`
	Status       string          `json:"status"`
	CreatedBy    string          `json:"created_by"`
	CreatedRole  string          `json:"created_role"`
	ApprovedBy   string          `json:"approved_by,omitempty"`
	ApprovedRole string          `json:"approved_role,omitempty"`
	Reason       string          `json:"reason"`
	Supersedes   *uuid.UUID      `json:"supersedes_id,omitempty"`
	RetiredAt    *time.Time      `json:"retired_at,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
	Definition   json.RawMessage `json:"definition"`
}

type UFISAdminStore interface {
	CreateDraft(context.Context, UFISKind, json.RawMessage, string, string, string, *uuid.UUID) (UFISVersion, error)
	ListVersions(context.Context, string, []uuid.UUID, UFISKind) ([]UFISVersion, error)
	GetVersion(context.Context, string, []uuid.UUID, UFISKind, uuid.UUID) (UFISVersion, error)
	Transition(context.Context, string, []uuid.UUID, UFISKind, uuid.UUID, string, string, string, string) (UFISVersion, error)
}

var (
	ErrInvalidUFISDefinition = errors.New("admin: invalid UFIS definition")
	ErrUFISVersionNotFound   = errors.New("admin: UFIS version not found")
	ErrUFISStateConflict     = errors.New("admin: UFIS lifecycle state conflict")
)

func ValidateUFISKind(kind UFISKind) bool {
	return kind == UFISRule || kind == UFISMapping
}

func ValidateUFISDefinition(kind UFISKind, raw json.RawMessage) error {
	if !ValidateUFISKind(kind) || !json.Valid(raw) {
		return ErrInvalidUFISDefinition
	}
	switch kind {
	case UFISRule:
		var definition FinancialRuleDefinition
		if json.Unmarshal(raw, &definition) != nil ||
			blank(definition.RuleID, definition.Version, definition.NameAr, definition.Description,
				definition.EventCode, definition.RecognitionBasis, definition.MeasurementBasis,
				definition.ReasonCode, definition.Outcome, definition.ReversalPolicy) ||
			!isJSONType(definition.EligibilityPredicate, '{') ||
			!validUFISWindow(definition.Scope, definition.EffectiveFrom, definition.EffectiveTo) {
			return ErrInvalidUFISDefinition
		}
		if err := rules.ValidateRuleDefinition(definition.toRule()); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidUFISDefinition, err)
		}
	case UFISMapping:
		var definition AccountingMappingDefinition
		if json.Unmarshal(raw, &definition) != nil ||
			blank(definition.MappingID, definition.Version, definition.FinancialEventCode, definition.NameAr, definition.Description) ||
			len(definition.FunctionalCurrency) != 3 || definition.FunctionalCurrency != strings.ToUpper(definition.FunctionalCurrency) ||
			definition.FunctionalCurrency[0] < 'A' || definition.FunctionalCurrency[0] > 'Z' ||
			definition.FunctionalCurrency[1] < 'A' || definition.FunctionalCurrency[1] > 'Z' ||
			definition.FunctionalCurrency[2] < 'A' || definition.FunctionalCurrency[2] > 'Z' ||
			!validUFISWindow(definition.Scope, definition.EffectiveFrom, definition.EffectiveTo) {
			return ErrInvalidUFISDefinition
		}
		if err := mapping.ValidateJournalTemplate(definition.JournalTemplate); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidUFISDefinition, err)
		}
	}
	return nil
}

// toRule projects the administrative definition onto the canonical rules model.
// The validation-only ID is generated here because persisted rule records own
// their own database identity.
func (definition FinancialRuleDefinition) toRule() rules.Rule {
	companyID := uuid.Nil
	if definition.Scope.CompanyID != nil {
		companyID = *definition.Scope.CompanyID
	}
	knowledgeReleaseID := uuid.Nil
	if definition.KnowledgeReleaseID != nil {
		knowledgeReleaseID = *definition.KnowledgeReleaseID
	}
	return rules.Rule{
		ID:                   uuid.New(),
		RuleID:               definition.RuleID,
		Version:              definition.Version,
		NameAr:               definition.NameAr,
		Description:          definition.Description,
		EventCode:            definition.EventCode,
		EligibilityPredicate: definition.EligibilityPredicate,
		RecognitionBasis:     definition.RecognitionBasis,
		MeasurementBasis:     definition.MeasurementBasis,
		ReasonCode:           definition.ReasonCode,
		Outcome:              contracts.DerivationOutcome(definition.Outcome),
		ReversalPolicy:       rules.ReversalPolicy(definition.ReversalPolicy),
		ScopeType:            rules.ScopeType(definition.Scope.Type),
		TenantID:             definition.Scope.TenantID,
		CompanyID:            companyID,
		KnowledgeReleaseID:   knowledgeReleaseID,
		EffectiveFrom:        definition.EffectiveFrom,
		EffectiveTo:          definition.EffectiveTo,
	}
}

func validUFISWindow(scope UFISScope, from time.Time, to *time.Time) bool {
	if from.IsZero() || (to != nil && !to.After(from)) {
		return false
	}
	switch scope.Type {
	case "GLOBAL":
		return scope.TenantID == "" && scope.CompanyID == nil
	case "TENANT":
		return strings.TrimSpace(scope.TenantID) != "" && scope.CompanyID == nil
	case "COMPANY":
		return strings.TrimSpace(scope.TenantID) != "" && scope.CompanyID != nil && *scope.CompanyID != uuid.Nil
	default:
		return false
	}
}

func blank(values ...string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return true
		}
	}
	return false
}

func isJSONType(value json.RawMessage, prefix byte) bool {
	trimmed := []byte(strings.TrimSpace(string(value)))
	return len(trimmed) > 0 && trimmed[0] == prefix && json.Valid(trimmed)
}
