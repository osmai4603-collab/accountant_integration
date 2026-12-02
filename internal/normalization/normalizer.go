package normalization

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/shopspring/decimal"
)

var (
	ErrMissingTransformer         = errors.New("normalization: missing transformer")
	ErrUnsupportedContractVersion = errors.New("normalization: unsupported contract version")
)

type TransformerKey struct {
	SourceSystem  string
	EventType     string
	SchemaVersion string
}

type Normalizer interface {
	Normalize(ctx context.Context, envelope contracts.EventEnvelope) (contracts.EconomicEvent, error)
}

type Transformer func(context.Context, contracts.EventEnvelope) (contracts.EconomicEvent, error)

type Registry struct {
	mu           sync.RWMutex
	transformers map[TransformerKey]Transformer
}

func NewRegistry() *Registry { return &Registry{transformers: make(map[TransformerKey]Transformer)} }

func NewDefaultRegistry() *Registry {
	registry := NewRegistry()
	_ = registry.Register(TransformerKey{SourceSystem: "pos", EventType: "commerce.sale.completed", SchemaVersion: "1.0"}, normalizeSaleCompleted)
	return registry
}

func (r *Registry) Register(key TransformerKey, transformer Transformer) error {
	if r == nil || transformer == nil || key.SourceSystem == "" || key.EventType == "" || key.SchemaVersion == "" {
		return errors.New("normalization: transformer key and implementation are required")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.transformers[key]; exists {
		return fmt.Errorf("normalization: transformer already registered for %s/%s/%s", key.SourceSystem, key.EventType, key.SchemaVersion)
	}
	r.transformers[key] = transformer
	return nil
}

func (r *Registry) Normalize(ctx context.Context, envelope contracts.EventEnvelope) (contracts.EconomicEvent, error) {
	if r == nil {
		return contracts.EconomicEvent{}, ErrMissingTransformer
	}
	key := TransformerKey{SourceSystem: envelope.SourceSystem, EventType: envelope.EventType, SchemaVersion: envelope.SchemaVersion}
	r.mu.RLock()
	transformer, ok := r.transformers[key]
	knownType := false
	for registered := range r.transformers {
		if registered.SourceSystem == key.SourceSystem && registered.EventType == key.EventType {
			knownType = true
			break
		}
	}
	r.mu.RUnlock()
	if !ok {
		if knownType {
			return contracts.EconomicEvent{}, ErrUnsupportedContractVersion
		}
		return contracts.EconomicEvent{}, ErrMissingTransformer
	}
	if err := ctx.Err(); err != nil {
		return contracts.EconomicEvent{}, err
	}
	return transformer(ctx, envelope)
}

type salePayload struct {
	SaleID      string            `json:"sale_id"`
	Currency    string            `json:"currency"`
	CustomerRef string            `json:"customer_ref"`
	Lines       []saleLine        `json:"lines"`
	Taxes       []saleTax         `json:"taxes"`
	Discounts   []saleDiscount    `json:"discounts"`
	Dimensions  map[string]string `json:"dimensions"`
	Totals      *saleTotals       `json:"totals"`
}

type saleLine struct {
	LineID      string            `json:"line_id"`
	ItemRef     string            `json:"item_ref"`
	Description string            `json:"description"`
	Quantity    decimal.Decimal   `json:"quantity"`
	Unit        string            `json:"unit"`
	UnitPrice   decimal.Decimal   `json:"unit_price"`
	NetAmount   decimal.Decimal   `json:"net_amount"`
	Dimensions  map[string]string `json:"dimensions"`
}

type saleTax struct {
	Code   string          `json:"tax_code"`
	Rate   decimal.Decimal `json:"rate"`
	Amount decimal.Decimal `json:"amount"`
}

type saleDiscount struct {
	Reason string          `json:"reason"`
	Amount decimal.Decimal `json:"amount"`
}

type saleTotals struct {
	Subtotal decimal.Decimal `json:"subtotal"`
	Discount decimal.Decimal `json:"discount"`
	Tax      decimal.Decimal `json:"tax"`
	Total    decimal.Decimal `json:"total"`
}

func normalizeSaleCompleted(ctx context.Context, envelope contracts.EventEnvelope) (contracts.EconomicEvent, error) {
	var source salePayload
	if err := json.Unmarshal(envelope.Payload, &source); err != nil {
		return contracts.EconomicEvent{}, fmt.Errorf("normalization: decode sale payload: %w", err)
	}
	if source.Lines == nil || source.Totals == nil {
		return contracts.EconomicEvent{}, errors.New("normalization: sale payload lines and totals are required")
	}
	if source.Currency == "" {
		return contracts.EconomicEvent{}, errors.New("normalization: sale payload currency is required")
	}
	event := contracts.EconomicEvent{Envelope: envelope, Currency: source.Currency, Dimensions: cloneMap(source.Dimensions)}
	if source.SaleID != "" {
		event.Documents = []contracts.DocumentRef{{Type: "sale", Number: source.SaleID}}
	}
	if source.CustomerRef != "" {
		event.Parties = []contracts.PartyRef{{Role: "customer", Ref: source.CustomerRef}}
	}
	for i, line := range source.Lines {
		if err := ctx.Err(); err != nil {
			return contracts.EconomicEvent{}, err
		}
		unitPrice, err := contracts.NewMoney(line.UnitPrice, source.Currency)
		if err != nil {
			return contracts.EconomicEvent{}, fmt.Errorf("normalization: line %d unit_price: %w", i, err)
		}
		netAmount, err := contracts.NewMoney(line.NetAmount, source.Currency)
		if err != nil {
			return contracts.EconomicEvent{}, fmt.Errorf("normalization: line %d net_amount: %w", i, err)
		}
		lineID := line.LineID
		if lineID == "" {
			lineID = fmt.Sprintf("line-%d", i+1)
		}
		event.Lines = append(event.Lines, contracts.EconomicLine{
			LineID: lineID, ItemRef: line.ItemRef, Description: line.Description,
			Quantity: line.Quantity, Unit: line.Unit, UnitPrice: unitPrice,
			NetAmount: netAmount, Dimensions: cloneMap(line.Dimensions),
		})
	}
	for _, tax := range source.Taxes {
		amount, err := contracts.NewMoney(tax.Amount, source.Currency)
		if err != nil {
			return contracts.EconomicEvent{}, fmt.Errorf("normalization: tax %q amount: %w", tax.Code, err)
		}
		event.Taxes = append(event.Taxes, contracts.TaxLine{TaxCode: tax.Code, Rate: tax.Rate, Amount: amount})
	}
	for _, discount := range source.Discounts {
		amount, err := contracts.NewMoney(discount.Amount, source.Currency)
		if err != nil {
			return contracts.EconomicEvent{}, fmt.Errorf("normalization: discount amount: %w", err)
		}
		event.Discounts = append(event.Discounts, contracts.DiscountLine{Reason: discount.Reason, Amount: amount})
	}
	var err error
	if event.Totals.Subtotal, err = contracts.NewMoney(source.Totals.Subtotal, source.Currency); err != nil {
		return contracts.EconomicEvent{}, fmt.Errorf("normalization: subtotal: %w", err)
	}
	if event.Totals.Discount, err = contracts.NewMoney(source.Totals.Discount, source.Currency); err != nil {
		return contracts.EconomicEvent{}, fmt.Errorf("normalization: discount total: %w", err)
	}
	if event.Totals.Tax, err = contracts.NewMoney(source.Totals.Tax, source.Currency); err != nil {
		return contracts.EconomicEvent{}, fmt.Errorf("normalization: tax total: %w", err)
	}
	if event.Totals.Total, err = contracts.NewMoney(source.Totals.Total, source.Currency); err != nil {
		return contracts.EconomicEvent{}, fmt.Errorf("normalization: total: %w", err)
	}
	return event, nil
}

func cloneMap(source map[string]string) map[string]string {
	if source == nil {
		return nil
	}
	copy := make(map[string]string, len(source))
	for key, value := range source {
		copy[key] = value
	}
	return copy
}
