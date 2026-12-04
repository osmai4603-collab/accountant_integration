package contracts

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
)

var (
	ErrInvalidCurrency  = errors.New("invalid ISO 4217 currency code")
	ErrCurrencyMismatch = errors.New("cannot combine different currencies")
	ErrInvalidPrecision = errors.New("amount exceeds currency precision")
	ErrInvalidMoneyJSON = errors.New("invalid money JSON")
)

// Money is an immutable value object for an exact amount and an ISO 4217
// currency code. Its JSON representation stays compatible with the original
// exported fields: {"amount": <decimal>, "currency": "<code>"}.
//
// The supported ISO 4217 code subset and minor-unit snapshot follow the lists
// published by SIX. Historical codes are retained for replaying old events.
type Money struct {
	amount   decimal.Decimal
	currency string
}

var currencyMinorUnits = makeCurrencyMinorUnits()

// MinorUnits returns the ISO 4217 minor-unit exponent for a supported currency.
func MinorUnits(currency string) int {
	units, ok := currencyMinorUnits[strings.ToUpper(strings.TrimSpace(currency))]
	if !ok {
		return -1
	}
	return int(units)
}

func makeCurrencyMinorUnits() map[string]int32 {
	units := make(map[string]int32)
	for code := range strings.FieldsSeq(`
		AED AFN ALL AMD ANG AOA ARS AUD AWG AZN BAM BBD BDT BGN BHD BIF BMD BND
		BOB BOV BRL BSD BTN BWP BYN BZD CAD CDF CHE CHF CHW CLF CLP CNY COP COU
		CRC CUP CVE CZK DJF DKK DOP DZD EGP ERN ETB EUR FJD FKP GBP GEL GHS GIP
		GMD GNF GTQ GYD HKD HNL HTG HUF IDR ILS INR IQD IRR ISK JMD JOD JPY KES
		KGS KHR KMF KPW KRW KWD KYD KZT LAK LBP LKR LRD LSL LYD MAD MDL MGA MKD
		MMK MNT MOP MRU MUR MVR MWK MXN MXV MYR MZN NAD NGN NIO NOK NPR NZD OMR
		PAB PEN PGK PHP PKR PLN PYG QAR RON RSD RUB RWF SAR SBD SCR SDG SEK SGD
		SHP SLE SLL SOS SRD SSP STN SVC SYP SZL THB TJS TMT TND TOP TRY TTD TWD
		TZS UAH UGX USD USN UYI UYU UYW UZS VED VES VND VUV WST XAF XCD XCG XOF
		XPF YER ZAR ZMW ZWG CUC VEF
	`) {
		units[code] = 2
	}

	for _, code := range strings.Fields("BIF CLP DJF GNF ISK JPY KMF KRW PYG RWF UGX UYI VND VUV XAF XOF XPF") {
		units[code] = 0
	}
	for _, code := range strings.Fields("BHD IQD JOD KWD LYD OMR TND") {
		units[code] = 3
	}
	for _, code := range strings.Fields("CLF UYW") {
		units[code] = 4
	}
	return units
}

// NewMoney creates a Money value after validating the currency and amount
// against that currency's ISO 4217 minor-unit exponent.
func NewMoney(amount decimal.Decimal, currency string) (Money, error) {
	value := Money{amount: amount, currency: currency}
	if err := value.ValidatePrecision(); err != nil {
		return Money{}, err
	}
	return value, nil
}

// Amount returns the exact decimal amount. The returned decimal is immutable;
// arithmetic methods return new Money values.
func (m Money) Amount() decimal.Decimal { return m.amount }

// Currency returns the ISO 4217 alphabetic currency code.
func (m Money) Currency() string { return m.currency }

// Add returns the exact sum of two values in the same currency.
func (m Money) Add(other Money) (Money, error) {
	if err := m.ValidatePrecision(); err != nil {
		return Money{}, err
	}
	if err := other.ValidatePrecision(); err != nil {
		return Money{}, err
	}
	if m.currency != other.currency {
		return Money{}, fmt.Errorf("%w: %s and %s", ErrCurrencyMismatch, m.currency, other.currency)
	}
	return Money{amount: m.amount.Add(other.amount), currency: m.currency}, nil
}

// Sub returns the exact difference of two values in the same currency.
func (m Money) Sub(other Money) (Money, error) {
	if err := m.ValidatePrecision(); err != nil {
		return Money{}, err
	}
	if err := other.ValidatePrecision(); err != nil {
		return Money{}, err
	}
	if m.currency != other.currency {
		return Money{}, fmt.Errorf("%w: %s and %s", ErrCurrencyMismatch, m.currency, other.currency)
	}
	return Money{amount: m.amount.Sub(other.amount), currency: m.currency}, nil
}

// IsZero reports whether the amount is numerically zero.
func (m Money) IsZero() bool { return m.amount.IsZero() }

// Equals reports whether both the currency and exact numeric amount match.
func (m Money) Equals(other Money) bool {
	return m.currency == other.currency && m.amount.Equal(other.amount)
}

// ValidatePrecision verifies that the currency is supported and the amount
// has no non-zero fractional digits beyond its minor-unit exponent.
func (m Money) ValidatePrecision() error {
	minorUnits, ok := currencyMinorUnits[m.currency]
	if !ok {
		return fmt.Errorf("%w: %q", ErrInvalidCurrency, m.currency)
	}
	if !m.amount.Truncate(minorUnits).Equal(m.amount) {
		return fmt.Errorf("%w: %s allows %d fractional digits", ErrInvalidPrecision, m.currency, minorUnits)
	}
	return nil
}

// ValidateScale is an alias for ValidatePrecision kept to match the original
// implementation-plan terminology.
func (m Money) ValidateScale() error { return m.ValidatePrecision() }

// MarshalJSON preserves the public JSON contract while refusing to emit an
// invalid zero-value or otherwise malformed Money.
func (m Money) MarshalJSON() ([]byte, error) {
	if err := m.ValidatePrecision(); err != nil {
		return nil, err
	}
	return json.Marshal(struct {
		Amount   decimal.Decimal `json:"amount"`
		Currency string          `json:"currency"`
	}{Amount: m.amount, Currency: m.currency})
}

// UnmarshalJSON validates both the ISO 4217 currency and its minor-unit scale
// before assigning the decoded value.
func (m *Money) UnmarshalJSON(data []byte) error {
	if m == nil {
		return fmt.Errorf("%w: nil receiver", ErrInvalidMoneyJSON)
	}
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return fmt.Errorf("%w: null is not a money value", ErrInvalidMoneyJSON)
	}

	var wire struct {
		Amount   *decimal.Decimal `json:"amount"`
		Currency string           `json:"currency"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidMoneyJSON, err)
	}
	if wire.Amount == nil {
		return fmt.Errorf("%w: amount is required", ErrInvalidMoneyJSON)
	}
	decoded, err := NewMoney(*wire.Amount, wire.Currency)
	if err != nil {
		return err
	}
	*m = decoded
	return nil
}
