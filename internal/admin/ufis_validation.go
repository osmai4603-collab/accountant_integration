package admin

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
)

func (h *Handler) requireDefinitionScope(principal security.ActorPrincipal, kind UFISKind, raw json.RawMessage) error {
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
		return h.tenant.RequireCompany(principal, scope.TenantID, *scope.CompanyID)
	default:
		return ErrInvalidUFISDefinition
	}
}

func validateDefinitionStrict(kind UFISKind, raw json.RawMessage) error {
	if !json.Valid(raw) {
		return ErrInvalidUFISDefinition
	}
	var target any
	switch kind {
	case UFISRule:
		target = &FinancialRuleDefinition{}
	case UFISMapping:
		target = &AccountingMappingDefinition{}
	default:
		return ErrInvalidUFISDefinition
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return ErrInvalidUFISDefinition
	}
	return ValidateUFISDefinition(kind, raw)
}

func ufisPathTarget(r *http.Request) (UFISKind, uuid.UUID, bool) {
	var kind UFISKind
	switch r.PathValue("kind") {
	case "rules":
		kind = UFISRule
	case "mappings":
		kind = UFISMapping
	default:
		return "", uuid.Nil, false
	}
	id, err := uuid.Parse(strings.TrimSpace(r.PathValue("id")))
	return kind, id, err == nil && id != uuid.Nil
}

func sameDefinitionScope(old json.RawMessage, kind UFISKind, next json.RawMessage) bool {
	type storedScope struct {
		ScopeType string     `json:"scope_type"`
		TenantID  string     `json:"tenant_id"`
		CompanyID *uuid.UUID `json:"company_id"`
	}
	var existing storedScope
	if json.Unmarshal(old, &existing) != nil {
		return false
	}
	var scope UFISScope
	if kind == UFISRule {
		var definition FinancialRuleDefinition
		if json.Unmarshal(next, &definition) != nil {
			return false
		}
		scope = definition.Scope
	} else {
		var definition AccountingMappingDefinition
		if json.Unmarshal(next, &definition) != nil {
			return false
		}
		scope = definition.Scope
	}
	return existing.ScopeType == scope.Type && existing.TenantID == scope.TenantID && sameOptionalUUID(existing.CompanyID, scope.CompanyID)
}

func sameOptionalUUID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func cloneUFISDefinition(kind UFISKind, raw json.RawMessage, version string, from time.Time, to *time.Time) (json.RawMessage, error) {
	var definition any
	switch kind {
	case UFISRule:
		var stored struct {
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
			ScopeType            string          `json:"scope_type"`
			TenantID             *string         `json:"tenant_id"`
			CompanyID            *uuid.UUID      `json:"company_id"`
			KnowledgeReleaseID   *uuid.UUID      `json:"knowledge_release_id"`
		}
		if err := json.Unmarshal(raw, &stored); err != nil {
			return nil, err
		}
		d := FinancialRuleDefinition{RuleID: stored.RuleID, Version: version, NameAr: stored.NameAr,
			Description: stored.Description, EventCode: stored.EventCode, EligibilityPredicate: stored.EligibilityPredicate,
			RecognitionBasis: stored.RecognitionBasis, MeasurementBasis: stored.MeasurementBasis,
			ReasonCode: stored.ReasonCode, Outcome: stored.Outcome, ReversalPolicy: stored.ReversalPolicy,
			Scope:              scopeFromStored(stored.ScopeType, stored.TenantID, stored.CompanyID),
			KnowledgeReleaseID: stored.KnowledgeReleaseID, EffectiveFrom: from, EffectiveTo: to}
		definition = d
	case UFISMapping:
		var stored struct {
			MappingID          string          `json:"mapping_id"`
			Version            string          `json:"version"`
			FinancialEventCode string          `json:"financial_event_code"`
			NameAr             string          `json:"name_ar"`
			Description        string          `json:"description"`
			JournalTemplate    json.RawMessage `json:"journal_template"`
			FunctionalCurrency string          `json:"functional_currency"`
			ExchangeRateSource *string         `json:"exchange_rate_source"`
			ScopeType          string          `json:"scope_type"`
			TenantID           *string         `json:"tenant_id"`
			CompanyID          *uuid.UUID      `json:"company_id"`
			KnowledgeReleaseID *uuid.UUID      `json:"knowledge_release_id"`
		}
		if err := json.Unmarshal(raw, &stored); err != nil {
			return nil, err
		}
		exchange := ""
		if stored.ExchangeRateSource != nil {
			exchange = *stored.ExchangeRateSource
		}
		d := AccountingMappingDefinition{MappingID: stored.MappingID, Version: version,
			FinancialEventCode: stored.FinancialEventCode, NameAr: stored.NameAr, Description: stored.Description,
			JournalTemplate: stored.JournalTemplate, FunctionalCurrency: stored.FunctionalCurrency,
			ExchangeRateSource: exchange, Scope: scopeFromStored(stored.ScopeType, stored.TenantID, stored.CompanyID),
			KnowledgeReleaseID: stored.KnowledgeReleaseID, EffectiveFrom: from, EffectiveTo: to}
		definition = d
	default:
		return nil, ErrInvalidUFISDefinition
	}
	result, err := json.Marshal(definition)
	return result, err
}

func scopeFromStored(scopeType string, tenant *string, company *uuid.UUID) UFISScope {
	result := UFISScope{Type: scopeType, CompanyID: company}
	if tenant != nil {
		result.TenantID = *tenant
	}
	return result
}
