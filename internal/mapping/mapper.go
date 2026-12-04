package mapping

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/gateway"
	"github.com/osmai4603-collab/accountant_integration/internal/identity"
	"github.com/osmai4603-collab/accountant_integration/internal/routing"
	"github.com/shopspring/decimal"
)

var (
	ErrMappingNotFound   = errors.New("mapping: no effective mapping configured")
	ErrInvalidMapping    = errors.New("mapping: invalid mapping configuration")
	ErrUnbalancedDraft   = errors.New("mapping: generated journal draft is not balanced")
	ErrDimensionUnmapped = errors.New("mapping: event dimension has no approved crosswalk")
)

type Mapping struct {
	ID            uuid.UUID
	Version       int
	EffectiveFrom time.Time
	EffectiveTo   *time.Time
	Rules         json.RawMessage
}

func (m Mapping) IsEffectiveAt(at time.Time) bool {
	return !at.IsZero() && !m.EffectiveFrom.IsZero() && !at.Before(m.EffectiveFrom) &&
		(m.EffectiveTo == nil || at.Before(*m.EffectiveTo))
}

type MappingStore interface {
	EffectiveMapping(ctx context.Context, tenant identity.TenantContext, eventType string, effectiveAt time.Time) (Mapping, error)
}

type Mapper interface {
	Map(ctx context.Context, tenant identity.TenantContext, event contracts.EconomicEvent, route routing.ProcessingRoute) (MappingResult, error)
}

type MappingResult struct {
	Command        gateway.EngineCommand
	MappingID      uuid.UUID
	MappingVersion int
}

type Service struct {
	store      MappingStore
	actorID    string
	fxProvider ExchangeRateProvider
}

func NewService(store MappingStore, actorID string) (*Service, error) {
	if store == nil {
		return nil, errors.New("mapping: mapping store is required")
	}
	actorID = strings.TrimSpace(actorID)
	if actorID == "" {
		actorID = "accountant-integration-worker"
	}
	return &Service{store: store, actorID: actorID, fxProvider: FixedSameCurrencyProvider{}}, nil
}

// NewServiceWithFXProvider creates a mapping service with an explicit FX provider.
func NewServiceWithFXProvider(store MappingStore, actorID string, provider ExchangeRateProvider) (*Service, error) {
	service, err := NewService(store, actorID)
	if err != nil {
		return nil, err
	}
	if provider == nil {
		return nil, errors.New("mapping: exchange rate provider is required")
	}
	service.fxProvider = provider
	return service, nil
}

// SetExchangeRateProvider replaces the provider for a constructed service.
func (s *Service) SetExchangeRateProvider(provider ExchangeRateProvider) error {
	if s == nil {
		return errors.New("mapping: mapping service is nil")
	}
	if provider == nil {
		return errors.New("mapping: exchange rate provider is required")
	}
	s.fxProvider = provider
	return nil
}

type saleMappingRules struct {
	JournalID           uuid.UUID                             `json:"journal_id"`
	FunctionalCurrency  string                                `json:"functional_currency"`
	ExchangeRate        decimal.Decimal                       `json:"exchange_rate"`
	CashAccountID       uuid.UUID                             `json:"cash_account_id"`
	RevenueAccountID    uuid.UUID                             `json:"revenue_account_id"`
	DiscountAccountID   *uuid.UUID                            `json:"discount_account_id,omitempty"`
	TaxAccountIDs       map[string]uuid.UUID                  `json:"tax_account_ids"`
	DimensionCrosswalks map[string]map[string]DimensionTarget `json:"dimension_crosswalks,omitempty"`
}

// DimensionTarget maps one external dimension value to engine master data IDs.
type DimensionTarget struct {
	PartnerID      *uuid.UUID `json:"partner_id,omitempty"`
	CostCenterID   *uuid.UUID `json:"cost_center_id,omitempty"`
	ProjectID      *uuid.UUID `json:"project_id,omitempty"`
	SegmentID      *uuid.UUID `json:"segment_id,omitempty"`
	BusinessUnitID *uuid.UUID `json:"business_unit_id,omitempty"`
}

func (s *Service) Map(ctx context.Context, tenant identity.TenantContext, event contracts.EconomicEvent, route routing.ProcessingRoute) (MappingResult, error) {
	if s == nil || s.store == nil {
		return MappingResult{}, ErrMappingNotFound
	}
	if route != routing.RouteJournalDraft {
		return MappingResult{}, fmt.Errorf("%w: %s", ErrInvalidMapping, route)
	}
	selected, err := s.store.EffectiveMapping(ctx, tenant, event.Envelope.EventType, event.Envelope.EffectiveAt)
	if err != nil {
		return MappingResult{}, err
	}
	if selected.ID == uuid.Nil || selected.Version < 1 || !selected.IsEffectiveAt(event.Envelope.EffectiveAt) {
		return MappingResult{}, ErrInvalidMapping
	}
	var rules saleMappingRules
	if err := json.Unmarshal(selected.Rules, &rules); err != nil {
		return MappingResult{}, fmt.Errorf("%w: decode rules: %v", ErrInvalidMapping, err)
	}
	if rules.JournalID == uuid.Nil || rules.CashAccountID == uuid.Nil || rules.RevenueAccountID == uuid.Nil {
		return MappingResult{}, fmt.Errorf("%w: journal, cash, and revenue account IDs are required", ErrInvalidMapping)
	}
	functionalCurrency := strings.ToUpper(strings.TrimSpace(rules.FunctionalCurrency))
	if functionalCurrency == "" {
		functionalCurrency = event.Currency
	}
	if functionalCurrency != event.Currency {
		return MappingResult{}, fmt.Errorf("%w: MVP JournalDraft mapping requires the event and functional currencies to match", ErrInvalidMapping)
	}
	exchangeRate := rules.ExchangeRate
	if exchangeRate.IsZero() {
		exchangeRate = decimal.NewFromInt(1)
	}
	if exchangeRate.Cmp(decimal.NewFromInt(1)) != 0 {
		return MappingResult{}, fmt.Errorf("%w: MVP JournalDraft mapping requires an exchange rate of 1", ErrInvalidMapping)
	}

	base := gateway.EngineCommand{
		EventID: event.Envelope.EventID, EventType: event.Envelope.EventType,
		ActorID: s.actorID, TenantID: tenant.TenantID, CompanyID: tenant.CompanyID,
		LedgerID: tenant.LedgerID, JournalID: rules.JournalID,
		SourceSystem: tenant.SourceSystem, CorrelationID: event.Envelope.CorrelationID,
		IdempotencyKey: event.Envelope.IdempotencyKey,
		EffectiveAt:    event.Envelope.EffectiveAt, PostingAt: event.Envelope.EffectiveAt,
		Description:         "Commerce sale " + event.Envelope.SourceEventID,
		TransactionCurrency: event.Currency, ExchangeRate: exchangeRate,
	}
	var debits, credits decimal.Decimal
	appendLine := func(accountID uuid.UUID, amount decimal.Decimal, debit bool, dims map[string]string) error {
		if accountID == uuid.Nil {
			return ErrInvalidMapping
		}
		target, err := resolveDimensions(rules.DimensionCrosswalks, dims)
		if err != nil {
			return err
		}
		line := gateway.DraftLine{AccountID: accountID, TransactionAmount: amount.Abs(), TransactionCurrency: event.Currency, ExchangeRate: exchangeRate}
		if debit {
			line.FunctionalDebit = amount.Abs()
			debits = debits.Add(amount.Abs())
		} else {
			line.FunctionalCredit = amount.Abs()
			credits = credits.Add(amount.Abs())
		}
		line.PartnerID, line.CostCenterID = target.PartnerID, target.CostCenterID
		line.ProjectID, line.SegmentID = target.ProjectID, target.SegmentID
		line.BusinessUnitID = target.BusinessUnitID
		base.Lines = append(base.Lines, line)
		return nil
	}

	if err := appendLine(rules.CashAccountID, event.Totals.Total.Amount(), true, event.Dimensions); err != nil {
		return MappingResult{}, err
	}
	for _, line := range event.Lines {
		dimensions := mergeDimensions(event.Dimensions, line.Dimensions)
		if err := appendLine(rules.RevenueAccountID, line.NetAmount.Amount(), false, dimensions); err != nil {
			return MappingResult{}, err
		}
	}
	if !event.Totals.Discount.Amount().IsZero() {
		if rules.DiscountAccountID == nil || *rules.DiscountAccountID == uuid.Nil {
			return MappingResult{}, fmt.Errorf("%w: discount account is required for a discounted sale", ErrInvalidMapping)
		}
		if err := appendLine(*rules.DiscountAccountID, event.Totals.Discount.Amount(), true, event.Dimensions); err != nil {
			return MappingResult{}, err
		}
	}
	for _, tax := range event.Taxes {
		if tax.Amount.Amount().IsZero() {
			continue
		}
		accountID := rules.TaxAccountIDs[tax.TaxCode]
		if accountID == uuid.Nil {
			return MappingResult{}, fmt.Errorf("%w: tax account %q is required", ErrInvalidMapping, tax.TaxCode)
		}
		if err := appendLine(accountID, tax.Amount.Amount(), false, event.Dimensions); err != nil {
			return MappingResult{}, err
		}
	}
	if !debits.Equal(credits) {
		return MappingResult{}, fmt.Errorf("%w: debit %s does not equal credit %s", ErrUnbalancedDraft, debits, credits)
	}
	return MappingResult{Command: base, MappingID: selected.ID, MappingVersion: selected.Version}, nil
}

func mergeDimensions(eventDimensions, lineDimensions map[string]string) map[string]string {
	merged := make(map[string]string, len(eventDimensions)+len(lineDimensions))
	for key, value := range eventDimensions {
		merged[key] = value
	}
	for key, value := range lineDimensions {
		merged[key] = value
	}
	return merged
}

func resolveDimensions(crosswalks map[string]map[string]DimensionTarget, dimensions map[string]string) (DimensionTarget, error) {
	var combined DimensionTarget
	for name, externalValue := range dimensions {
		valueMap, ok := crosswalks[name]
		if !ok {
			return DimensionTarget{}, fmt.Errorf("%w: %s", ErrDimensionUnmapped, name)
		}
		target, ok := valueMap[externalValue]
		if !ok {
			return DimensionTarget{}, fmt.Errorf("%w: %s=%s", ErrDimensionUnmapped, name, externalValue)
		}
		if err := mergeTarget(&combined, target); err != nil {
			return DimensionTarget{}, err
		}
	}
	return combined, nil
}

func mergeTarget(into *DimensionTarget, from DimensionTarget) error {
	for _, pair := range []struct {
		name string
		to   **uuid.UUID
		from *uuid.UUID
	}{{"partner_id", &into.PartnerID, from.PartnerID}, {"cost_center_id", &into.CostCenterID, from.CostCenterID}, {"project_id", &into.ProjectID, from.ProjectID}, {"segment_id", &into.SegmentID, from.SegmentID}, {"business_unit_id", &into.BusinessUnitID, from.BusinessUnitID}} {
		if pair.from == nil {
			continue
		}
		if *pair.to != nil && **pair.to != *pair.from {
			return fmt.Errorf("%w: conflicting %s values", ErrInvalidMapping, pair.name)
		}
		copy := *pair.from
		*pair.to = &copy
	}
	return nil
}
