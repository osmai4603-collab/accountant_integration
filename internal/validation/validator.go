package validation

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/sectors"
	"github.com/shopspring/decimal"
)

type ValidationIssue struct {
	Code     string `json:"code"`
	Category string `json:"category"`
	Pointer  string `json:"pointer"`
	Title    string `json:"title"`
	Detail   string `json:"detail"`
}

// ValidationReport follows RFC 9457 Problem Details and aggregates all issues.
type ValidationReport struct {
	Type   string            `json:"type"`
	Title  string            `json:"title"`
	Status int               `json:"status"`
	Detail string            `json:"detail"`
	Issues []ValidationIssue `json:"issues,omitempty"`
}

func (r ValidationReport) Valid() bool { return len(r.Issues) == 0 }

type Validator interface {
	Validate(ctx context.Context, event contracts.EconomicEvent) ValidationReport
}

var ErrDuplicateEventType = errors.New("validation: event type already registered")

type EventValidationPolicy struct {
	RequireLines         bool
	RequireDocument      bool
	RequireCustomer      bool
	ProhibitSupplier     bool
	RequirePositiveTotal bool
}

type validationIssueAdder func(code, category, pointer, title, detail string)

type EconomicValidator struct {
	mu       sync.RWMutex
	policies map[string]EventValidationPolicy
}

func NewValidator() *EconomicValidator {
	modules, err := sectors.NewDefaultModuleRegistry()
	if err != nil {
		return &EconomicValidator{policies: make(map[string]EventValidationPolicy)}
	}
	return NewValidatorFromModules(modules)
}

func NewValidatorFromModules(modules *sectors.ModuleRegistry) *EconomicValidator {
	policies := make(map[string]EventValidationPolicy)
	for _, sector := range modules.All() {
		for _, event := range sector.Events {
			policies[event.EventType] = EventValidationPolicy{
				RequireLines:         event.ValidationPolicy.RequireLines,
				RequireDocument:      event.ValidationPolicy.RequireDocument,
				RequireCustomer:      event.ValidationPolicy.RequireCustomer,
				ProhibitSupplier:     event.ValidationPolicy.ProhibitSupplier,
				RequirePositiveTotal: event.ValidationPolicy.RequirePositiveTotal,
			}
		}
	}
	return &EconomicValidator{policies: policies}
}

func (v *EconomicValidator) RegisterEventType(eventType string, policy EventValidationPolicy) error {
	if v == nil || eventType == "" {
		return errors.New("validation: event type is required")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.policies == nil {
		v.policies = make(map[string]EventValidationPolicy)
	}
	if _, exists := v.policies[eventType]; exists {
		return ErrDuplicateEventType
	}
	v.policies[eventType] = policy
	return nil
}

func (v *EconomicValidator) Validate(ctx context.Context, event contracts.EconomicEvent) ValidationReport {
	report := ValidationReport{Type: "urn:problem:accountant-integration:economic-validation", Title: "Economic event validation failed", Status: 422}
	add := func(code, category, pointer, title, detail string) {
		report.Issues = append(report.Issues, ValidationIssue{Code: code, Category: category, Pointer: pointer, Title: title, Detail: detail})
	}
	if err := ctx.Err(); err != nil {
		add("VALIDATION_CANCELLED", "processing", "", "Validation cancelled", err.Error())
		return report
	}

	v.mu.RLock()
	policy, supported := v.policies[event.Envelope.EventType]
	v.mu.RUnlock()

	if !supported {
		add("UNSUPPORTED_EVENT_TYPE", "SCHEMA_VIOLATION", "/envelope/event_type", "Unsupported event type", "The event type has no registered structural validation policy.")
	}
	validateEnvelopeAndMoneyInvariants(event, add)

	// Structural checks run before arithmetic checks that require these fields.
	if supported && policy.RequireLines && len(event.Lines) == 0 {
		add("REQUIRED_FIELD", "SCHEMA_VIOLATION", "/lines", "At least one line is required", "This event type must contain one or more economic lines.")
	}
	if supported && (policy.RequireDocument || policy.RequireCustomer || policy.ProhibitSupplier || policy.RequirePositiveTotal) {
		documentFound := false
		for _, document := range event.Documents {
			if document.Number != "" {
				documentFound = true
				break
			}
		}
		if policy.RequireDocument && !documentFound {
			add("REQUIRED_FIELD", "SCHEMA_VIOLATION", "/document_id", "Document ID is required", "This event type must identify the source document.")
		}
		customerFound := false
		for _, party := range event.Parties {
			if party.Role == "customer" && party.Ref != "" {
				customerFound = true
			}
			if policy.ProhibitSupplier && party.Role == "supplier" {
				add("PROHIBITED_PARTY", "SCHEMA_VIOLATION", "/parties", "Supplier party is prohibited", "This event type must not contain supplier parties.")
			}
		}
		if policy.RequireCustomer && !customerFound {
			add("REQUIRED_FIELD", "SCHEMA_VIOLATION", "/customer_ref", "Customer reference is required", "This event type must identify the customer.")
		}
		if policy.RequirePositiveTotal && !event.Totals.Total.Amount().IsPositive() {
			add("INVALID_TOTAL", "ARITHMETIC_INCONSISTENCY", "/totals/total", "Advance total must be positive", "Advance payments require a positive total.")
		}
	}
	for i, line := range event.Lines {
		if line.ItemRef == "" {
			add("REQUIRED_FIELD", "SCHEMA_VIOLATION", fmt.Sprintf("/lines/%d/item_ref", i), "Item reference is required", "Each economic line must identify its item.")
		}
		if line.Quantity.IsZero() || line.Quantity.IsNegative() {
			add("INVALID_QUANTITY", "SCHEMA_VIOLATION", fmt.Sprintf("/lines/%d/quantity", i), "Quantity must be positive", "Economic line quantities must be greater than zero.")
		}
		if line.UnitPrice.Amount().IsNegative() {
			add("INVALID_UNIT_PRICE", "SCHEMA_VIOLATION", fmt.Sprintf("/lines/%d/unit_price", i), "Unit price cannot be negative", "Unit prices must be zero or greater.")
		}
		if line.NetAmount.Amount().IsNegative() {
			add("INVALID_NET_AMOUNT", "SCHEMA_VIOLATION", fmt.Sprintf("/lines/%d/net_amount", i), "Net amount cannot be negative", "Net amounts must be zero or greater.")
		}
	}
	for i, tax := range event.Taxes {
		if tax.TaxCode == "" {
			add("REQUIRED_FIELD", "SCHEMA_VIOLATION", fmt.Sprintf("/taxes/%d/tax_code", i), "Tax code is required", "Each tax line must identify its tax category.")
		}
		if tax.Rate.IsNegative() {
			add("INVALID_TAX_RATE", "SCHEMA_VIOLATION", fmt.Sprintf("/taxes/%d/rate", i), "Tax rate cannot be negative", "Tax rates must be zero or greater.")
		}
	}
	for i, discount := range event.Discounts {
		if discount.Amount.Amount().IsNegative() {
			add("INVALID_DISCOUNT", "SCHEMA_VIOLATION", fmt.Sprintf("/discounts/%d/amount", i), "Discount cannot be negative", "Discount amounts must be zero or greater.")
		}
	}
	lineSubtotal := decimal.Zero
	for i, line := range event.Lines {
		if line.NetAmount.ValidatePrecision() != nil || line.UnitPrice.ValidatePrecision() != nil {
			continue
		}
		if line.NetAmount.Currency() != event.Currency || line.UnitPrice.Currency() != event.Currency {
			add("CURRENCY_MISMATCH", "SEMANTIC_OR_CURRENCY_ERROR", fmt.Sprintf("/lines/%d", i), "Line currency differs from event currency", "All economic lines and totals must use the event currency.")
			continue
		}
		lineSubtotal = lineSubtotal.Add(line.NetAmount.Amount())
		if !line.UnitPrice.Amount().Mul(line.Quantity).Round(currencyScale(event.Currency)).Equal(line.NetAmount.Amount()) {
			add("LINE_AMOUNT_MISMATCH", "ARITHMETIC_INCONSISTENCY", fmt.Sprintf("/lines/%d/net_amount", i), "Line net amount does not balance", "Unit price multiplied by quantity must equal the net amount at the currency's minor-unit precision.")
		}
	}
	if len(event.Lines) > 0 && event.Totals.Subtotal.ValidatePrecision() == nil && !lineSubtotal.Equal(event.Totals.Subtotal.Amount()) {
		add("SUBTOTAL_MISMATCH", "ARITHMETIC_INCONSISTENCY", "/totals/subtotal", "Subtotal does not balance", "Subtotal must equal the sum of economic line net amounts.")
	}

	taxTotal := decimal.Zero
	for i, tax := range event.Taxes {
		if tax.Amount.ValidatePrecision() != nil {
			continue
		}
		if tax.Amount.Currency() != event.Currency {
			add("CURRENCY_MISMATCH", "SEMANTIC_OR_CURRENCY_ERROR", fmt.Sprintf("/taxes/%d/amount", i), "Tax currency differs from event currency", "All tax amounts must use the event currency.")
			continue
		}
		taxTotal = taxTotal.Add(tax.Amount.Amount())
	}
	if event.Totals.Tax.ValidatePrecision() == nil && !taxTotal.Equal(event.Totals.Tax.Amount()) {
		add("TAX_TOTAL_MISMATCH", "ARITHMETIC_INCONSISTENCY", "/totals/tax", "Tax total does not balance", "The tax total must equal the sum of tax line amounts.")
	}

	discountTotal := decimal.Zero
	for i, discount := range event.Discounts {
		if discount.Amount.ValidatePrecision() != nil {
			continue
		}
		if discount.Amount.Currency() != event.Currency {
			add("CURRENCY_MISMATCH", "SEMANTIC_OR_CURRENCY_ERROR", fmt.Sprintf("/discounts/%d/amount", i), "Discount currency differs from event currency", "All discounts must use the event currency.")
			continue
		}
		discountTotal = discountTotal.Add(discount.Amount.Amount())
	}
	if event.Totals.Discount.ValidatePrecision() == nil && !discountTotal.Equal(event.Totals.Discount.Amount()) {
		add("DISCOUNT_TOTAL_MISMATCH", "ARITHMETIC_INCONSISTENCY", "/totals/discount", "Discount total does not balance", "The discount total must equal the sum of discount line amounts.")
	}

	for _, total := range []struct {
		name  string
		value contracts.Money
	}{{"subtotal", event.Totals.Subtotal}, {"discount", event.Totals.Discount}, {"tax", event.Totals.Tax}, {"total", event.Totals.Total}} {
		if total.value.Currency() != event.Currency {
			add("CURRENCY_MISMATCH", "SEMANTIC_OR_CURRENCY_ERROR", "/totals/"+total.name, "Total currency differs from event currency", "All totals must use the event currency.")
		}
	}
	if event.Totals.Subtotal.ValidatePrecision() == nil && event.Totals.Discount.ValidatePrecision() == nil &&
		event.Totals.Tax.ValidatePrecision() == nil && event.Totals.Total.ValidatePrecision() == nil {
		expectedTotal := event.Totals.Subtotal.Amount().Sub(event.Totals.Discount.Amount()).Add(event.Totals.Tax.Amount())
		if !expectedTotal.Equal(event.Totals.Total.Amount()) {
			add("TOTAL_MISMATCH", "ARITHMETIC_INCONSISTENCY", "/totals/total", "Event total does not balance", "Total must equal subtotal minus discounts plus tax.")
		}
	}
	if len(report.Issues) > 0 {
		report.Detail = fmt.Sprintf("The event has %d economic consistency issue(s).", len(report.Issues))
	}
	return report
}

func validateEnvelopeAndMoneyInvariants(event contracts.EconomicEvent, add validationIssueAdder) {
	if event.Envelope.EventID == "" {
		add("REQUIRED_FIELD", "SCHEMA_VIOLATION", "/envelope/event_id", "Event ID is required", "The canonical event envelope has no event_id.")
	}
	if event.Envelope.OccurredAt.IsZero() {
		add("REQUIRED_FIELD", "SCHEMA_VIOLATION", "/envelope/occurred_at", "Occurrence time is required", "The event envelope must include occurred_at.")
	}
	if event.Envelope.EffectiveAt.IsZero() {
		add("REQUIRED_FIELD", "SCHEMA_VIOLATION", "/envelope/effective_at", "Effective time is required", "The event envelope must include effective_at.")
	}
	if event.Currency == "" {
		add("REQUIRED_FIELD", "SCHEMA_VIOLATION", "/currency", "Currency is required", "The event must declare one transaction currency.")
	} else if _, err := contracts.NewMoney(decimal.Zero, event.Currency); err != nil {
		add("INVALID_CURRENCY", "SCHEMA_VIOLATION", "/currency", "Invalid currency", err.Error())
	}
	for i, line := range event.Lines {
		if err := line.UnitPrice.ValidatePrecision(); err != nil {
			add("INVALID_MONEY", "SCHEMA_VIOLATION", fmt.Sprintf("/lines/%d/unit_price", i), "Invalid unit price", err.Error())
		}
		if err := line.NetAmount.ValidatePrecision(); err != nil {
			add("INVALID_MONEY", "SCHEMA_VIOLATION", fmt.Sprintf("/lines/%d/net_amount", i), "Invalid net amount", err.Error())
		}
	}
	for _, total := range []struct {
		name  string
		value contracts.Money
	}{{"subtotal", event.Totals.Subtotal}, {"discount", event.Totals.Discount}, {"tax", event.Totals.Tax}, {"total", event.Totals.Total}} {
		if err := total.value.ValidatePrecision(); err != nil {
			add("INVALID_MONEY", "SCHEMA_VIOLATION", "/totals/"+total.name, "Invalid total amount", err.Error())
		}
	}
	for i, tax := range event.Taxes {
		if err := tax.Amount.ValidatePrecision(); err != nil {
			add("INVALID_MONEY", "SCHEMA_VIOLATION", fmt.Sprintf("/taxes/%d/amount", i), "Invalid tax amount", err.Error())
		}
	}
	for i, discount := range event.Discounts {
		if err := discount.Amount.ValidatePrecision(); err != nil {
			add("INVALID_MONEY", "SCHEMA_VIOLATION", fmt.Sprintf("/discounts/%d/amount", i), "Invalid discount amount", err.Error())
		}
	}
}

func currencyScale(currency string) int32 {
	// NewMoney has already validated the code and precision. The MVP supports
	// currencies with zero, two, three, or four minor-unit digits.
	switch currency {
	case "BIF", "CLP", "DJF", "GNF", "ISK", "JPY", "KMF", "KRW", "PYG", "RWF", "UGX", "UYI", "VND", "VUV", "XAF", "XOF", "XPF":
		return 0
	case "BHD", "IQD", "JOD", "KWD", "LYD", "OMR", "TND":
		return 3
	case "CLF", "UYW":
		return 4
	default:
		return 2
	}
}
