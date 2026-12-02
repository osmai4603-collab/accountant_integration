package contracts

import "github.com/shopspring/decimal"

// Money represents an exact monetary amount paired with an ISO-4217 currency code.
// Floating-point types are strictly prohibited (§6.5).
type Money struct {
	Amount   decimal.Decimal `json:"amount"`
	Currency string          `json:"currency"`
}

// PartyRef identifies a counterparty (customer, supplier, employee, etc.).
type PartyRef struct {
	Role string `json:"role"`
	Ref  string `json:"ref"`
	Name string `json:"name,omitempty"`
}

// DocumentRef links the economic event to an upstream source document.
type DocumentRef struct {
	Type   string `json:"type"`
	Number string `json:"number"`
}

// EconomicEvent is the canonical, sector-neutral representation of a business
// transaction prior to accounting interpretation (§6.3).
type EconomicEvent struct {
	Envelope   EventEnvelope     `json:"envelope"`
	Parties    []PartyRef        `json:"parties,omitempty"`
	Documents  []DocumentRef     `json:"documents,omitempty"`
	Lines      []EconomicLine    `json:"lines"`
	Taxes      []TaxLine         `json:"taxes,omitempty"`
	Discounts  []DiscountLine    `json:"discounts,omitempty"`
	Dimensions map[string]string `json:"dimensions,omitempty"`
	Currency   string            `json:"currency"`
	Totals     EventTotals       `json:"totals"`
}

// EconomicLine represents a single line item within an EconomicEvent.
type EconomicLine struct {
	LineID      string            `json:"line_id"`
	ItemRef     string            `json:"item_ref"`
	Description string            `json:"description,omitempty"`
	Quantity    decimal.Decimal   `json:"quantity"`
	Unit        string            `json:"unit"`
	UnitPrice   Money             `json:"unit_price"`
	NetAmount   Money             `json:"net_amount"`
	Dimensions  map[string]string `json:"dimensions,omitempty"`
}

// TaxLine represents a tax component attached to the economic event.
type TaxLine struct {
	TaxCode string          `json:"tax_code"`
	Rate    decimal.Decimal `json:"rate"`
	Amount  Money           `json:"amount"`
}

// DiscountLine represents a discount applied to the economic event.
type DiscountLine struct {
	Reason string `json:"reason,omitempty"`
	Amount Money  `json:"amount"`
}

// EventTotals summarizes canonical financial totals for validation and reconciliation.
type EventTotals struct {
	Subtotal Money `json:"subtotal"`
	Discount Money `json:"discount"`
	Tax      Money `json:"tax"`
	Total    Money `json:"total"`
}
