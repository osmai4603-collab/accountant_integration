package admin

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	adminport "github.com/osmai4603-collab/accountant_integration/internal/admin/port"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/mapping"
	"github.com/osmai4603-collab/accountant_integration/internal/rules"
)

type UFISKind = adminport.UFISKind

const (
	UFISRule    = adminport.UFISRule
	UFISMapping = adminport.UFISMapping
)

type UFISScope = adminport.UFISScope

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

type UFISVersion = adminport.UFISVersion
type UFISAdminStore = adminport.UFISAdminStore

var (
	ErrInvalidUFISDefinition = adminport.ErrInvalidUFISDefinition
	ErrUFISVersionNotFound   = adminport.ErrUFISVersionNotFound
	ErrUFISStateConflict     = adminport.ErrUFISStateConflict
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
