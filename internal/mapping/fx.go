package mapping

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/shopspring/decimal"
)

var ErrInvalidExchangeRate = errors.New("mapping: invalid or unavailable exchange rate")

// ExchangeRateQuote pins a resolved spot exchange rate and its provenance.
type ExchangeRateQuote struct {
	Rate     decimal.Decimal
	Source   string
	QuotedAt time.Time
}

// ExchangeRateProvider resolves a spot rate for a transaction date.
type ExchangeRateProvider interface {
	ResolveRate(ctx context.Context, fromCurrency, toCurrency string, effectiveAt time.Time, source string) (ExchangeRateQuote, error)
}

// FixedSameCurrencyProvider provides the only universal 1:1 provider.
type FixedSameCurrencyProvider struct{}

func (FixedSameCurrencyProvider) ResolveRate(_ context.Context, fromCurrency, toCurrency string, effectiveAt time.Time, source string) (ExchangeRateQuote, error) {
	from := strings.ToUpper(strings.TrimSpace(fromCurrency))
	to := strings.ToUpper(strings.TrimSpace(toCurrency))
	if contracts.MinorUnits(from) < 0 || contracts.MinorUnits(to) < 0 {
		return ExchangeRateQuote{}, fmt.Errorf("%w: unsupported currency", ErrInvalidExchangeRate)
	}
	if from != to {
		return ExchangeRateQuote{}, fmt.Errorf("%w: same-currency provider cannot convert %s to %s", ErrInvalidExchangeRate, from, to)
	}
	resolvedSource := strings.TrimSpace(source)
	if resolvedSource == "" {
		resolvedSource = "FIXED_1_TO_1"
	}
	quotedAt := effectiveAt
	return ExchangeRateQuote{Rate: decimal.NewFromInt(1), Source: resolvedSource, QuotedAt: quotedAt}, nil
}

// FXRateStore is implemented by persisted exchange-rate stores.
type FXRateStore interface {
	ResolveFXRate(ctx context.Context, fromCurrency, toCurrency string, effectiveAt time.Time, source string) (ExchangeRateQuote, error)
}

// StoredFXRateProvider resolves rates through an effective-dated FX rate store.
type StoredFXRateProvider struct {
	Store FXRateStore
}

func NewStoredFXRateProvider(store FXRateStore) *StoredFXRateProvider {
	return &StoredFXRateProvider{Store: store}
}

func (p *StoredFXRateProvider) ResolveRate(ctx context.Context, fromCurrency, toCurrency string, effectiveAt time.Time, source string) (ExchangeRateQuote, error) {
	from := strings.ToUpper(strings.TrimSpace(fromCurrency))
	to := strings.ToUpper(strings.TrimSpace(toCurrency))
	if contracts.MinorUnits(from) < 0 || contracts.MinorUnits(to) < 0 {
		return ExchangeRateQuote{}, fmt.Errorf("%w: unsupported currency", ErrInvalidExchangeRate)
	}
	if from == to {
		return FixedSameCurrencyProvider{}.ResolveRate(ctx, from, to, effectiveAt, source)
	}
	if p == nil || p.Store == nil {
		return ExchangeRateQuote{}, fmt.Errorf("%w: stored FX rate provider is not configured", ErrInvalidExchangeRate)
	}
	quote, err := p.Store.ResolveFXRate(ctx, from, to, effectiveAt, strings.TrimSpace(source))
	if err != nil {
		return ExchangeRateQuote{}, err
	}
	return validateExchangeRateQuote(from, to, effectiveAt, quote)
}

func validateExchangeRateQuote(from, to string, effectiveAt time.Time, quote ExchangeRateQuote) (ExchangeRateQuote, error) {
	if quote.Rate.IsZero() || quote.Rate.IsNegative() {
		return ExchangeRateQuote{}, fmt.Errorf("%w: rate must be positive", ErrInvalidExchangeRate)
	}
	if effectiveAt.IsZero() {
		return ExchangeRateQuote{}, fmt.Errorf("%w: effective_at is required", ErrInvalidExchangeRate)
	}
	if strings.TrimSpace(quote.Source) == "" {
		quote.Source = strings.TrimSpace(from + "_" + to)
	}
	return quote, nil
}
