package mapping

import (
	"context"
	"testing"
	"time"

	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/shopspring/decimal"
)

func TestMinorUnitsAndFixedSameCurrency(t *testing.T) {
	tests := map[string]int{"JPY": 0, "SAR": 2, "USD": 2, "BHD": 3, "UNKNOWN": -1}
	for currency, want := range tests {
		if got := contracts.MinorUnits(currency); got != want {
			t.Errorf("MinorUnits(%s)=%d, want %d", currency, got, want)
		}
	}
	at := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	quote, err := (FixedSameCurrencyProvider{}).ResolveRate(context.Background(), "SAR", "SAR", at, "")
	if err != nil {
		t.Fatal(err)
	}
	if !quote.Rate.Equal(decimal.NewFromInt(1)) || quote.Source != "FIXED_1_TO_1" || !quote.QuotedAt.Equal(at) {
		t.Fatalf("unexpected same-currency quote: %#v", quote)
	}
}

func TestStoredFXRateProviderFailClosed(t *testing.T) {
	provider := NewStoredFXRateProvider(nil)
	_, err := provider.ResolveRate(context.Background(), "USD", "SAR", time.Now(), "CENTRAL_BANK_SPOT")
	if err == nil {
		t.Fatal("missing stored FX provider must fail closed")
	}
	for _, rate := range []decimal.Decimal{decimal.Zero, decimal.RequireFromString("-1")} {
		store := fxStoreStub{quote: ExchangeRateQuote{Rate: rate, Source: "TEST"}}
		_, err := NewStoredFXRateProvider(store).ResolveRate(context.Background(), "USD", "SAR", time.Now(), "TEST")
		if err == nil {
			t.Fatalf("invalid stored rate %s must fail closed", rate)
		}
	}
}

type fxStoreStub struct {
	quote ExchangeRateQuote
}

func (s fxStoreStub) ResolveFXRate(context.Context, string, string, time.Time, string) (ExchangeRateQuote, error) {
	return s.quote, nil
}
