package admin

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/mapping"
	"github.com/osmai4603-collab/accountant_integration/internal/rules"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
)

func TestUFISRuleValidationParityWithRulesPackage(t *testing.T) {
	valid := parityRuleDefinition()
	raw, err := json.Marshal(valid)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateUFISDefinition(UFISRule, raw); err != nil {
		t.Fatalf("administrative validation rejected a valid rule: %v", err)
	}
	if err := valid.toRule().Validate(); err != nil {
		t.Fatalf("canonical Rule.Validate rejected a valid rule: %v", err)
	}
	if err := rules.ValidateRuleDefinition(valid.toRule()); err != nil {
		t.Fatalf("canonical rule validation rejected a valid rule: %v", err)
	}

	cases := map[string]FinancialRuleDefinition{}
	unsupportedMeasurement := valid
	unsupportedMeasurement.MeasurementBasis = "PERCENTAGE"
	cases["unsupported measurement"] = unsupportedMeasurement
	accountPredicate := valid
	accountPredicate.EligibilityPredicate = json.RawMessage(`{"all":[{"field":"account_id","operator":"eq","value":"x"}]}`)
	cases["account predicate"] = accountPredicate
	noImpact := valid
	noImpact.Outcome = string(contracts.DerivationOutcomeNoImpact)
	noImpact.EligibilityPredicate = json.RawMessage(`{"all":[],"on_match":"ELIGIBLE"}`)
	cases["no-impact selects eligible"] = noImpact

	for name, definition := range cases {
		t.Run(name, func(t *testing.T) {
			raw, err := json.Marshal(definition)
			if err != nil {
				t.Fatal(err)
			}
			if err := ValidateUFISDefinition(UFISRule, raw); !errors.Is(err, ErrInvalidUFISDefinition) {
				t.Fatalf("administrative error = %v, want ErrInvalidUFISDefinition", err)
			}
			if err := rules.ValidateRuleDefinition(definition.toRule()); err == nil {
				t.Fatal("canonical validation accepted a definition rejected by the administrative gateway")
			}
		})
	}
}

func TestUFISMappingValidationParityWithMappingPackage(t *testing.T) {
	valid := parityMappingDefinition()
	raw, err := json.Marshal(valid)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateUFISDefinition(UFISMapping, raw); err != nil {
		t.Fatalf("administrative validation rejected a valid mapping: %v", err)
	}
	if err := mapping.ValidateJournalTemplate(valid.JournalTemplate); err != nil {
		t.Fatalf("canonical template validation rejected a valid mapping: %v", err)
	}

	invalid := valid
	invalid.JournalTemplate = json.RawMessage(`{"lines":[]}`)
	raw, err = json.Marshal(invalid)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateUFISDefinition(UFISMapping, raw); !errors.Is(err, ErrInvalidUFISDefinition) {
		t.Fatalf("administrative error = %v, want ErrInvalidUFISDefinition", err)
	}
	if err := mapping.ValidateJournalTemplate(invalid.JournalTemplate); !errors.Is(err, mapping.ErrInvalidMapping) {
		t.Fatalf("canonical error = %v, want mapping.ErrInvalidMapping", err)
	}
}

func TestUFISCreateDraftRejectsRuleRejectedByEvaluation(t *testing.T) {
	cases := map[string]FinancialRuleDefinition{}
	unsupportedMeasurement := parityRuleDefinition()
	unsupportedMeasurement.MeasurementBasis = "PERCENTAGE"
	cases["unsupported measurement"] = unsupportedMeasurement
	accountPredicate := parityRuleDefinition()
	accountPredicate.EligibilityPredicate = json.RawMessage(`{"all":[{"field":"account_id","operator":"eq","value":"x"}]}`)
	cases["account predicate"] = accountPredicate
	noImpact := parityRuleDefinition()
	noImpact.Outcome = string(contracts.DerivationOutcomeNoImpact)
	noImpact.EligibilityPredicate = json.RawMessage(`{"all":[],"on_match":"ELIGIBLE"}`)
	cases["no-impact selects eligible"] = noImpact

	for name, definition := range cases {
		t.Run(name, func(t *testing.T) {
			company := uuid.New()
			store := &fakeUFISStore{}
			handler, _, secret := makeUFISHandler(t, company, store)
			mux := http.NewServeMux()
			handler.Register(mux)
			definition.Scope = UFISScope{Type: string(rules.ScopeCompany), TenantID: "tenant-a", CompanyID: &company}
			body, err := json.Marshal(map[string]any{"reason": "invalid definition", "definition": definition})
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodPost, "/admin/v1/ufis/rules", strings.NewReader(string(body)))
			request.Header.Set("Authorization", "Bearer "+signedToken(t, secret, company, security.RoleConfigAdmin))
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)
			if response.Code != http.StatusBadRequest || store.createCalls != 0 {
				t.Fatalf("status=%d calls=%d body=%s", response.Code, store.createCalls, response.Body.String())
			}
		})
	}
}

func parityRuleDefinition() FinancialRuleDefinition {
	company := uuid.New()
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	return FinancialRuleDefinition{
		RuleID: "sale-rule", Version: "1", NameAr: "قاعدة", Description: "sale rule",
		EventCode: "SALE_REVENUE", EligibilityPredicate: json.RawMessage(`{}`),
		RecognitionBasis: "IFRS_15", MeasurementBasis: "TRANSACTION_AMOUNT", ReasonCode: "SALE",
		Outcome: string(contracts.DerivationOutcomeSingle), ReversalPolicy: string(rules.ReversalNone),
		Scope:         UFISScope{Type: string(rules.ScopeCompany), TenantID: "tenant-a", CompanyID: &company},
		EffectiveFrom: from,
	}
}

func parityMappingDefinition() AccountingMappingDefinition {
	company := uuid.New()
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	template, _ := json.Marshal(map[string]any{
		"journal_id":        uuid.NewString(),
		"debit_account_id":  uuid.NewString(),
		"credit_account_id": uuid.NewString(),
	})
	return AccountingMappingDefinition{
		MappingID: "sale-map", Version: "1", FinancialEventCode: "SALE_REVENUE",
		NameAr: "خريطة", Description: "sale mapping", JournalTemplate: template, FunctionalCurrency: "SAR",
		Scope:         UFISScope{Type: string(rules.ScopeCompany), TenantID: "tenant-a", CompanyID: &company},
		EffectiveFrom: from,
	}
}
