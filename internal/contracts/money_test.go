package contracts

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/shopspring/decimal"
)

func TestNewMoneyValidatesISO4217CurrencyAndPrecision(t *testing.T) {
	for _, test := range []struct {
		name     string
		amount   string
		currency string
		wantErr  error
	}{
		{name: "zero minor units", amount: "125", currency: "JPY"},
		{name: "two minor units", amount: "125.67", currency: "SAR"},
		{name: "two minor units USD", amount: "125.67", currency: "USD"},
		{name: "two minor units EUR", amount: "125.67", currency: "EUR"},
		{name: "three minor units", amount: "125.678", currency: "KWD"},
		{name: "three minor units BHD", amount: "125.678", currency: "BHD"},
		{name: "three minor units OMR", amount: "125.678", currency: "OMR"},
		{name: "three minor units JOD", amount: "125.678", currency: "JOD"},
		{name: "four minor units", amount: "1.2345", currency: "CLF"},
		{name: "invalid amount of fractional digits", amount: "1.001", currency: "JPY", wantErr: ErrInvalidPrecision},
		{name: "invalid second minor unit", amount: "1.231", currency: "SAR", wantErr: ErrInvalidPrecision},
		{name: "invalid fourth minor unit", amount: "1.2345", currency: "KWD", wantErr: ErrInvalidPrecision},
		{name: "lowercase code", amount: "1", currency: "sar", wantErr: ErrInvalidCurrency},
		{name: "unknown code", amount: "1", currency: "ZZZ", wantErr: ErrInvalidCurrency},
		{name: "long code", amount: "1", currency: "USDT", wantErr: ErrInvalidCurrency},
		{name: "empty code", amount: "1", currency: "", wantErr: ErrInvalidCurrency},
	} {
		t.Run(test.name, func(t *testing.T) {
			amount := mustDecimal(t, test.amount)
			money, err := NewMoney(amount, test.currency)
			if test.wantErr != nil {
				if !errors.Is(err, test.wantErr) {
					t.Fatalf("NewMoney() error = %v, want %v", err, test.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("NewMoney() error = %v", err)
			}
			if !money.Amount().Equal(amount) || money.Currency() != test.currency {
				t.Fatalf("NewMoney() = (%s, %s), want (%s, %s)", money.Amount(), money.Currency(), amount, test.currency)
			}
		})
	}
}

func TestMoneyValidatePrecisionAcceptsTrailingZeroes(t *testing.T) {
	money, err := NewMoney(mustDecimal(t, "1.230"), "SAR")
	if err != nil {
		t.Fatalf("NewMoney() rejected an exact two-decimal value with a trailing zero: %v", err)
	}
	if err := money.ValidateScale(); err != nil {
		t.Fatalf("ValidateScale() error = %v", err)
	}
}

func TestMoneyAddAndSubRequireMatchingCurrencies(t *testing.T) {
	left := mustMoney(t, "10.25", "SAR")
	right := mustMoney(t, "0.75", "SAR")
	otherCurrency := mustMoney(t, "1.00", "USD")

	sum, err := left.Add(right)
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	if !sum.Amount().Equal(mustDecimal(t, "11.00")) || sum.Currency() != "SAR" {
		t.Fatalf("Add() = (%s, %s), want (11.00, SAR)", sum.Amount(), sum.Currency())
	}

	difference, err := left.Sub(right)
	if err != nil {
		t.Fatalf("Sub() error = %v", err)
	}
	if !difference.Amount().Equal(mustDecimal(t, "9.50")) || difference.Currency() != "SAR" {
		t.Fatalf("Sub() = (%s, %s), want (9.50, SAR)", difference.Amount(), difference.Currency())
	}

	if _, err := left.Add(otherCurrency); !errors.Is(err, ErrCurrencyMismatch) {
		t.Fatalf("Add() mixed-currency error = %v, want ErrCurrencyMismatch", err)
	}
	if _, err := left.Sub(otherCurrency); !errors.Is(err, ErrCurrencyMismatch) {
		t.Fatalf("Sub() mixed-currency error = %v, want ErrCurrencyMismatch", err)
	}
	if !left.Amount().Equal(mustDecimal(t, "10.25")) || !right.Amount().Equal(mustDecimal(t, "0.75")) {
		t.Fatal("Add() or Sub() mutated an input value")
	}
}

func TestMoneyEqualityAndZero(t *testing.T) {
	if !mustMoney(t, "0.00", "SAR").IsZero() {
		t.Fatal("zero amount IsZero() = false")
	}
	if mustMoney(t, "0.01", "SAR").IsZero() {
		t.Fatal("non-zero amount IsZero() = true")
	}
	if !mustMoney(t, "1.20", "SAR").Equals(mustMoney(t, "1.2", "SAR")) {
		t.Fatal("Equals() should compare numeric decimal values")
	}
	if mustMoney(t, "1.20", "SAR").Equals(mustMoney(t, "1.20", "USD")) {
		t.Fatal("Equals() should include currency")
	}
}

func TestMoneyJSONRoundTripPreservesContractAndValidatesInput(t *testing.T) {
	original := mustMoney(t, "125.60", "SAR")
	encoded, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	var shape map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &shape); err != nil {
		t.Fatalf("json.Unmarshal() shape error = %v", err)
	}
	if len(shape) != 2 || shape["amount"] == nil || shape["currency"] == nil {
		t.Fatalf("JSON shape = %s, want only amount and currency", encoded)
	}
	var decoded Money
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("Money.UnmarshalJSON() error = %v", err)
	}
	if !original.Equals(decoded) {
		t.Fatalf("JSON round-trip = (%s, %s), want (%s, %s)", decoded.Amount(), decoded.Currency(), original.Amount(), original.Currency())
	}

	zero := mustMoney(t, "0", "SAR")
	event := EconomicEvent{
		Currency: "SAR",
		Totals: EventTotals{
			Subtotal: zero,
			Discount: zero,
			Tax:      zero,
			Total:    original,
		},
	}
	eventJSON, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("EconomicEvent json.Marshal() error = %v", err)
	}
	var decodedEvent EconomicEvent
	if err := json.Unmarshal(eventJSON, &decodedEvent); err != nil {
		t.Fatalf("EconomicEvent json.Unmarshal() error = %v", err)
	}
	if !event.Totals.Total.Equals(decodedEvent.Totals.Total) {
		t.Fatalf("EconomicEvent nested Money round-trip = (%s, %s), want (%s, %s)", decodedEvent.Totals.Total.Amount(), decodedEvent.Totals.Total.Currency(), original.Amount(), original.Currency())
	}

	for _, invalidJSON := range []string{
		`null`,
		`{"currency":"SAR"}`,
		`{"amount":1.001,"currency":"SAR"}`,
		`{"amount":1,"currency":"ZZZ"}`,
	} {
		var invalid Money
		if err := json.Unmarshal([]byte(invalidJSON), &invalid); err == nil {
			t.Errorf("json.Unmarshal(%s) error = nil, want validation error", invalidJSON)
		}
	}

	if _, err := json.Marshal(Money{}); err == nil {
		t.Fatal("json.Marshal() of invalid zero value returned no error")
	}
}

func mustMoney(t *testing.T, amount, currency string) Money {
	t.Helper()
	money, err := NewMoney(mustDecimal(t, amount), currency)
	if err != nil {
		t.Fatalf("NewMoney(%q, %q) error = %v", amount, currency, err)
	}
	return money
}

func mustDecimal(t *testing.T, value string) decimal.Decimal {
	t.Helper()
	amount, err := decimal.NewFromString(value)
	if err != nil {
		t.Fatalf("decimal.NewFromString(%q) error = %v", value, err)
	}
	return amount
}
