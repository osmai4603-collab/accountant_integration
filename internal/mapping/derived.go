package mapping

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/gateway"
	"github.com/osmai4603-collab/accountant_integration/internal/identity"
	"github.com/osmai4603-collab/accountant_integration/internal/routing"
	"github.com/osmai4603-collab/accountant_integration/internal/rules"
	"github.com/shopspring/decimal"
)

var (
	// ErrDerivedNotPostable means the rule decision does not authorize a
	// JournalDraft. Mapping must not override the rule outcome.
	ErrDerivedNotPostable = errors.New("mapping: derived event is not eligible for posting")
	// ErrDerivedMappingNotFound means no effective accounting mapping exists for
	// the derived financial event code.
	ErrDerivedMappingNotFound = errors.New("mapping: no effective accounting mapping configured for derived event")
	// ErrMultipleDerivedDrafts means the compatibility MapDerived API was used
	// for a mapping that intentionally produces a posting set.
	ErrMultipleDerivedDrafts = errors.New("mapping: derived event maps to multiple JournalDrafts")
)

// DerivedMapping is a versioned UFIS accounting mapping effective for a derived
// financial event code.
type DerivedMapping struct {
	ID                 uuid.UUID
	MappingID          string
	Version            string
	FinancialEventCode string
	FunctionalCurrency string
	ExchangeRateSource string
	JournalTemplate    json.RawMessage
	KnowledgeReleaseID uuid.UUID
	EffectiveFrom      time.Time
	EffectiveTo        *time.Time
}

// IsEffectiveAt reports whether the mapping is active at the supplied instant.
func (m DerivedMapping) IsEffectiveAt(at time.Time) bool {
	return !at.IsZero() && !m.EffectiveFrom.IsZero() && !at.Before(m.EffectiveFrom) &&
		(m.EffectiveTo == nil || at.Before(*m.EffectiveTo))
}

// DerivedMappingStore resolves effective-dated UFIS accounting mappings.
type DerivedMappingStore interface {
	EffectiveDerivedMapping(ctx context.Context, tenant identity.TenantContext, financialEventCode string, effectiveAt time.Time) (DerivedMapping, error)
}

// DerivedMapper maps an eligible derived financial event to an EngineCommand.
type DerivedMapper interface {
	MapDerived(ctx context.Context, tenant identity.TenantContext, event contracts.DerivedFinancialEvent, decision rules.Evaluation, route routing.ProcessingRoute) (DerivedMappingResult, error)
}

// DerivedMultiMapper supports 1-to-0/1/N accounting mapping. The zero case is
// returned for a non-postable rule decision; a mapping configuration may return
// one or multiple balanced JournalDraft commands for an eligible event.
type DerivedMultiMapper interface {
	MapDerivedMany(ctx context.Context, tenant identity.TenantContext, event contracts.DerivedFinancialEvent, decision rules.Evaluation, route routing.ProcessingRoute) ([]DerivedMappingResult, error)
}

// DerivedMappingResult carries the engine command and pinned provenance.
type DerivedMappingResult struct {
	Command            gateway.EngineCommand
	CommandKey         string
	MappingID          string
	MappingRecordID    uuid.UUID
	MappingVersion     string
	RuleID             string
	RuleVersion        string
	KnowledgeReleaseID string
}

// derivedJournalTemplate is the UFIS accounting mapping template. It owns
// account IDs and dimension crosswalks; it must not own eligibility logic.
type derivedJournalTemplate struct {
	JournalID           uuid.UUID                             `json:"journal_id"`
	CashAccountID       *uuid.UUID                            `json:"cash_account_id,omitempty"`
	DebitAccountID      *uuid.UUID                            `json:"debit_account_id,omitempty"`
	CreditAccountID     *uuid.UUID                            `json:"credit_account_id,omitempty"`
	TaxAccountID        *uuid.UUID                            `json:"tax_account_id,omitempty"`
	DimensionCrosswalks map[string]map[string]DimensionTarget `json:"dimension_crosswalks,omitempty"`
	JournalDrafts       []derivedJournalPart                  `json:"journal_drafts,omitempty"`
}

type derivedJournalPart struct {
	Key             string          `json:"key"`
	JournalID       uuid.UUID       `json:"journal_id,omitempty"`
	DebitAccountID  *uuid.UUID      `json:"debit_account_id,omitempty"`
	CreditAccountID *uuid.UUID      `json:"credit_account_id,omitempty"`
	AmountRatio     decimal.Decimal `json:"amount_ratio"`
}

// MapDerived converts an eligible derived financial event into a balanced
// JournalDraft command. It preserves the rule decision as authoritative:
// DEFERRED and NOT_APPLICABLE produce no command and no side effects.
func (s *Service) MapDerived(ctx context.Context, tenant identity.TenantContext, event contracts.DerivedFinancialEvent, decision rules.Evaluation, route routing.ProcessingRoute) (DerivedMappingResult, error) {
	results, err := s.MapDerivedMany(ctx, tenant, event, decision, route)
	if err != nil {
		return DerivedMappingResult{}, err
	}
	switch len(results) {
	case 0:
		return DerivedMappingResult{}, fmt.Errorf("%w: mapping produced no command", ErrDerivedNotPostable)
	case 1:
		return results[0], nil
	default:
		return DerivedMappingResult{}, ErrMultipleDerivedDrafts
	}
}

// MapDerivedMany maps an eligible derived event to zero, one, or multiple
// balanced JournalDraft commands. A multi-draft template splits the measured
// amount by stable semantic keys and requires its ratios to sum exactly to 1.
func (s *Service) MapDerivedMany(ctx context.Context, tenant identity.TenantContext, event contracts.DerivedFinancialEvent, decision rules.Evaluation, route routing.ProcessingRoute) ([]DerivedMappingResult, error) {
	if s == nil || s.store == nil {
		return nil, ErrDerivedMappingNotFound
	}
	if route != routing.RouteJournalDraft {
		return nil, fmt.Errorf("%w: %s", ErrInvalidMapping, route)
	}
	if err := event.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidMapping, err)
	}
	if decision.RuleID == "" || decision.RuleVersion == "" {
		return nil, fmt.Errorf("%w: rule decision must pin rule id and version", ErrInvalidMapping)
	}
	if decision.Outcome != rules.OutcomeEligible {
		if decision.Outcome == rules.OutcomeDeferred || decision.Outcome == rules.OutcomeNotApplicable {
			return nil, nil
		}
		return nil, fmt.Errorf("%w: outcome %s", ErrDerivedNotPostable, decision.Outcome)
	}
	if err := decision.MeasuredAmount.ValidatePrecision(); err != nil {
		return nil, fmt.Errorf("%w: measured amount: %v", ErrInvalidMapping, err)
	}
	if !decision.MeasuredAmount.Equals(event.Amount) {
		return nil, fmt.Errorf("%w: rule measured amount must match derived event amount", ErrInvalidMapping)
	}

	store, ok := s.store.(DerivedMappingStore)
	if !ok {
		return nil, ErrDerivedMappingNotFound
	}
	selected, err := store.EffectiveDerivedMapping(ctx, tenant, event.FinancialEventCode, event.EffectiveAt)
	if err != nil {
		return nil, err
	}
	if selected.ID == uuid.Nil || strings.TrimSpace(selected.MappingID) == "" || strings.TrimSpace(selected.Version) == "" ||
		selected.KnowledgeReleaseID == uuid.Nil || !selected.IsEffectiveAt(event.EffectiveAt) {
		return nil, ErrInvalidMapping
	}
	if selected.FinancialEventCode != event.FinancialEventCode {
		return nil, fmt.Errorf("%w: mapping event code %q does not match %q", ErrInvalidMapping, selected.FinancialEventCode, event.FinancialEventCode)
	}
	if strings.TrimSpace(decision.KnowledgeReleaseID) == "" || decision.KnowledgeReleaseID != selected.KnowledgeReleaseID.String() {
		return nil, fmt.Errorf("%w: rule and accounting mapping must use the same KnowledgeReleaseID", ErrInvalidMapping)
	}

	var template derivedJournalTemplate
	if err := json.Unmarshal(selected.JournalTemplate, &template); err != nil {
		return nil, fmt.Errorf("%w: decode journal template: %v", ErrInvalidMapping, err)
	}
	parts, err := normalizeJournalParts(template)
	if err != nil {
		return nil, err
	}

	functionalCurrency := strings.ToUpper(strings.TrimSpace(selected.FunctionalCurrency))
	if functionalCurrency == "" {
		functionalCurrency = event.Currency
	}
	if contracts.MinorUnits(functionalCurrency) < 0 {
		return nil, fmt.Errorf("%w: unsupported functional currency %q", ErrInvalidMapping, functionalCurrency)
	}
	provider := s.fxProvider
	if provider == nil {
		provider = FixedSameCurrencyProvider{}
	}
	quote, err := provider.ResolveRate(ctx, event.Currency, functionalCurrency, event.EffectiveAt, selected.ExchangeRateSource)
	if err != nil {
		return nil, fmt.Errorf("%w: resolve exchange rate: %v", ErrInvalidMapping, err)
	}
	if quote.Rate.IsZero() || quote.Rate.IsNegative() {
		return nil, fmt.Errorf("%w: exchange rate must be positive", ErrInvalidMapping)
	}
	exchangeRate := quote.Rate
	exchangeRateSource := strings.TrimSpace(quote.Source)
	if exchangeRateSource == "" {
		exchangeRateSource = strings.TrimSpace(selected.ExchangeRateSource)
	}

	amount := event.Amount.Amount().Abs()
	if amount.IsZero() {
		return nil, fmt.Errorf("%w: eligible derived event amount must be positive", ErrInvalidMapping)
	}
	eventScale := int32(contracts.MinorUnits(event.Currency))
	functionalScale := int32(contracts.MinorUnits(functionalCurrency))
	type fxAllocation struct {
		transaction decimal.Decimal
		functional  decimal.Decimal
	}
	allocations := make([]fxAllocation, len(parts))
	allocated := decimal.Zero
	for i, part := range parts {
		if i == len(parts)-1 {
			allocations[i].transaction = amount.Sub(allocated).Round(eventScale)
		} else {
			allocations[i].transaction = amount.Mul(part.AmountRatio).Round(eventScale)
			allocated = allocated.Add(allocations[i].transaction)
		}
		allocations[i].functional = allocations[i].transaction.Mul(exchangeRate).Round(functionalScale)
	}
	desiredFunctional := amount.Mul(exchangeRate).Round(functionalScale)
	allocatedFunctional := decimal.Zero
	for _, allocation := range allocations {
		allocatedFunctional = allocatedFunctional.Add(allocation.functional)
	}
	remainder := desiredFunctional.Sub(allocatedFunctional)
	if !remainder.IsZero() {
		allocations[len(allocations)-1].functional = allocations[len(allocations)-1].functional.Add(remainder)
	}
	results := make([]DerivedMappingResult, 0, len(parts))
	for i, part := range parts {
		journalID := part.JournalID
		if journalID == uuid.Nil {
			journalID = template.JournalID
		}
		if journalID == uuid.Nil {
			return nil, fmt.Errorf("%w: journal_id is required for journal draft %q", ErrInvalidMapping, part.Key)
		}
		debitAccount, creditAccount, err := resolveDerivedPartAccounts(template, part)
		if err != nil {
			return nil, err
		}
		measured, err := contracts.NewMoney(allocations[i].transaction, event.Currency)
		if err != nil {
			return nil, fmt.Errorf("%w: draft %q amount: %v", ErrInvalidMapping, part.Key, err)
		}
		functionalAmount, err := contracts.NewMoney(allocations[i].functional, functionalCurrency)
		if err != nil {
			return nil, fmt.Errorf("%w: draft %q functional amount: %v", ErrInvalidMapping, part.Key, err)
		}
		dimensions := map[string]string{}
		for key := range template.DimensionCrosswalks {
			switch key {
			case "financial_event_code":
				dimensions[key] = event.FinancialEventCode
			case "source_line_key":
				dimensions[key] = event.SourceLineKey
			case "semantic_target_key":
				dimensions[key] = event.SemanticTargetKey
			case "business_discriminator":
				dimensions[key] = event.BusinessDiscriminator
			default:
				return nil, fmt.Errorf("%w: derived event does not carry source dimension %q", ErrDimensionUnmapped, key)
			}
		}
		target, err := resolveDimensions(template.DimensionCrosswalks, dimensions)
		if err != nil {
			return nil, err
		}
		commandKey := event.SubIdempotencyKey
		if len(parts) > 1 {
			commandKey = contracts.ComputeSubIdempotencyKey(event.SubIdempotencyKey, "JOURNAL_DRAFT", part.Key, selected.MappingID+":"+selected.Version, event.SubIdempotencyKey)
		}
		command := gateway.EngineCommand{
			EventID:             event.ParentEventID,
			EventType:           event.FinancialEventCode,
			ActorID:             s.actorID,
			TenantID:            tenant.TenantID,
			CompanyID:           tenant.CompanyID,
			LedgerID:            tenant.LedgerID,
			JournalID:           journalID,
			SourceSystem:        tenant.SourceSystem,
			CorrelationID:       event.ParentEventID,
			IdempotencyKey:      commandKey,
			EffectiveAt:         event.EffectiveAt,
			PostingAt:           event.EffectiveAt,
			Description:         fmt.Sprintf("UFIS derived %s %s (%s)", event.FinancialEventCode, event.SourceLineKey, part.Key),
			TransactionCurrency: event.Currency,
			ExchangeRate:        exchangeRate,
			ExchangeRateSource:  exchangeRateSource,
			RateTimestamp:       quote.QuotedAt,
			FunctionalCurrency:  functionalCurrency,
			Lines: []gateway.DraftLine{
				derivedLine(debitAccount, measured.Amount().Abs(), event.Currency, exchangeRate, functionalCurrency, functionalAmount.Amount().Abs(), true, target),
				derivedLine(creditAccount, measured.Amount().Abs(), event.Currency, exchangeRate, functionalCurrency, functionalAmount.Amount().Abs(), false, target),
			},
		}
		if err := validateBalancedDraft(command.Lines); err != nil {
			return nil, err
		}
		results = append(results, DerivedMappingResult{
			Command: command, CommandKey: commandKey,
			MappingID: selected.MappingID, MappingRecordID: selected.ID, MappingVersion: selected.Version,
			RuleID: decision.RuleID, RuleVersion: decision.RuleVersion,
			KnowledgeReleaseID: selected.KnowledgeReleaseID.String(),
		})
	}
	return results, nil
}

func derivedLine(accountID uuid.UUID, amount decimal.Decimal, currency string, exchangeRate decimal.Decimal, functionalCurrency string, functionalAmount decimal.Decimal, debit bool, target DimensionTarget) gateway.DraftLine {
	line := gateway.DraftLine{
		AccountID:           accountID,
		TransactionAmount:   amount,
		TransactionCurrency: currency,
		ExchangeRate:        exchangeRate,
		FunctionalCurrency:  functionalCurrency,
		PartnerID:           target.PartnerID,
		CostCenterID:        target.CostCenterID,
		ProjectID:           target.ProjectID,
		SegmentID:           target.SegmentID,
		BusinessUnitID:      target.BusinessUnitID,
	}
	if debit {
		line.FunctionalDebit = functionalAmount
	} else {
		line.FunctionalCredit = functionalAmount
	}
	return line
}

func normalizeJournalParts(template derivedJournalTemplate) ([]derivedJournalPart, error) {
	if len(template.JournalDrafts) == 0 {
		if template.JournalID == uuid.Nil {
			return nil, fmt.Errorf("%w: journal_id is required", ErrInvalidMapping)
		}
		return []derivedJournalPart{{Key: "default", JournalID: template.JournalID,
			DebitAccountID: template.DebitAccountID, CreditAccountID: template.CreditAccountID,
			AmountRatio: decimal.NewFromInt(1)}}, nil
	}
	parts := append([]derivedJournalPart(nil), template.JournalDrafts...)
	seen := make(map[string]struct{}, len(parts))
	total := decimal.Zero
	for i := range parts {
		parts[i].Key = strings.TrimSpace(parts[i].Key)
		if parts[i].Key == "" {
			return nil, fmt.Errorf("%w: journal_drafts[%d].key is required", ErrInvalidMapping, i)
		}
		if _, exists := seen[parts[i].Key]; exists {
			return nil, fmt.Errorf("%w: duplicate journal draft key %q", ErrInvalidMapping, parts[i].Key)
		}
		seen[parts[i].Key] = struct{}{}
		if parts[i].AmountRatio.Sign() <= 0 {
			return nil, fmt.Errorf("%w: journal draft %q amount_ratio must be positive", ErrInvalidMapping, parts[i].Key)
		}
		total = total.Add(parts[i].AmountRatio)
	}
	if !total.Equal(decimal.NewFromInt(1)) {
		return nil, fmt.Errorf("%w: journal draft amount_ratio values must sum to 1 (got %s)", ErrInvalidMapping, total)
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].Key < parts[j].Key })
	return parts, nil
}

func resolveDerivedPartAccounts(template derivedJournalTemplate, part derivedJournalPart) (uuid.UUID, uuid.UUID, error) {
	debit, credit := part.DebitAccountID, part.CreditAccountID
	if debit == nil && credit == nil {
		debit, credit = template.DebitAccountID, template.CreditAccountID
	}
	if debit != nil || credit != nil {
		if debit == nil || *debit == uuid.Nil || credit == nil || *credit == uuid.Nil {
			return uuid.Nil, uuid.Nil, fmt.Errorf("%w: debit_account_id and credit_account_id are required", ErrInvalidMapping)
		}
		return *debit, *credit, nil
	}
	if template.CashAccountID != nil && *template.CashAccountID != uuid.Nil && template.TaxAccountID != nil && *template.TaxAccountID != uuid.Nil {
		// Minimal convenience for common cash/tax derived patterns; explicit
		// debit/credit IDs remain the canonical form.
		return *template.CashAccountID, *template.TaxAccountID, nil
	}
	return uuid.Nil, uuid.Nil, fmt.Errorf("%w: derived mapping requires debit_account_id and credit_account_id", ErrInvalidMapping)
}

func validateBalancedDraft(lines []gateway.DraftLine) error {
	var debit, credit decimal.Decimal
	for _, line := range lines {
		debit = debit.Add(line.FunctionalDebit)
		credit = credit.Add(line.FunctionalCredit)
	}
	if !debit.Equal(credit) {
		return fmt.Errorf("%w: debit %s does not equal credit %s", ErrUnbalancedDraft, debit, credit)
	}
	return nil
}
