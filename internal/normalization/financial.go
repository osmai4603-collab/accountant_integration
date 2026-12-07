package normalization

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/sectors"
	"github.com/shopspring/decimal"
)

type financialPayload struct {
	Currency            string              `json:"currency"`
	CustomerRef         string              `json:"customer_ref"`
	SupplierRef         string              `json:"supplier_ref"`
	DocumentID          string              `json:"document_id"`
	SaleID              string              `json:"sale_id"`
	Lines               []financialLine     `json:"lines"`
	Taxes               []financialTax      `json:"taxes"`
	Discounts           []financialDiscount `json:"discounts"`
	Dimensions          map[string]string   `json:"dimensions"`
	Totals              *financialTotals    `json:"totals"`
	OriginalInvoiceID   string              `json:"original_invoice_id"`
	ReferenceDocumentID string              `json:"reference_document_id"`
	OrderID             string              `json:"order_id"`
}

type financialLine struct {
	LineID      string            `json:"line_id"`
	ItemRef     string            `json:"item_ref"`
	Description string            `json:"description"`
	Quantity    decimal.Decimal   `json:"quantity"`
	Unit        string            `json:"unit"`
	UnitPrice   decimal.Decimal   `json:"unit_price"`
	NetAmount   decimal.Decimal   `json:"net_amount"`
	Dimensions  map[string]string `json:"dimensions"`
}

type financialTax struct {
	Code   string          `json:"tax_code"`
	Rate   decimal.Decimal `json:"rate"`
	Amount decimal.Decimal `json:"amount"`
}

type financialDiscount struct {
	Reason string          `json:"reason"`
	Amount decimal.Decimal `json:"amount"`
}

type financialTotals struct {
	Subtotal decimal.Decimal `json:"subtotal"`
	Discount decimal.Decimal `json:"discount"`
	Tax      decimal.Decimal `json:"tax"`
	Total    decimal.Decimal `json:"total"`
}

func normalizeFinancialPayload(ctx context.Context, envelope contracts.EventEnvelope) (contracts.EconomicEvent, error) {
	var source financialPayload
	if err := json.Unmarshal(envelope.Payload, &source); err != nil {
		return contracts.EconomicEvent{}, fmt.Errorf("normalization: decode %s payload: %w", envelope.EventType, err)
	}
	eventPolicy, knownEvent := sectors.Lookup(envelope.EventType)
	if source.Totals == nil {
		return contracts.EconomicEvent{}, fmt.Errorf("normalization: %s payload lines and totals are required", envelope.EventType)
	}
	if knownEvent && eventPolicy.RequireLines && source.Lines == nil {
		return contracts.EconomicEvent{}, fmt.Errorf("normalization: %s payload lines are required", envelope.EventType)
	}
	if knownEvent {
		if eventPolicy.ValidationPolicy.RequireDocument && source.DocumentID == "" && source.SaleID == "" {
			return contracts.EconomicEvent{}, fmt.Errorf("normalization: %s payload document_id is required", envelope.EventType)
		}
		if eventPolicy.ValidationPolicy.RequireCustomer && source.CustomerRef == "" {
			return contracts.EconomicEvent{}, fmt.Errorf("normalization: %s payload customer_ref is required", envelope.EventType)
		}
		if eventPolicy.ValidationPolicy.ProhibitSupplier && source.SupplierRef != "" {
			return contracts.EconomicEvent{}, fmt.Errorf("normalization: %s payload supplier_ref is prohibited", envelope.EventType)
		}
	}
	if source.Currency == "" {
		return contracts.EconomicEvent{}, errors.New("normalization: payload currency is required")
	}
	event := contracts.EconomicEvent{Envelope: envelope, Currency: source.Currency, Dimensions: cloneMap(source.Dimensions)}
	documentID := source.DocumentID
	if documentID == "" {
		documentID = source.SaleID
	}
	if documentID != "" {
		event.Documents = []contracts.DocumentRef{{Type: documentType(envelope.EventType), Number: documentID}}
	}
	if source.CustomerRef != "" {
		event.Parties = append(event.Parties, contracts.PartyRef{Role: "customer", Ref: source.CustomerRef})
	}
	if source.SupplierRef != "" {
		event.Parties = append(event.Parties, contracts.PartyRef{Role: "supplier", Ref: source.SupplierRef})
	}
	if source.OriginalInvoiceID != "" {
		event.Documents = append(event.Documents, contracts.DocumentRef{Type: "original_invoice", Number: source.OriginalInvoiceID})
	}
	if source.ReferenceDocumentID != "" {
		event.Documents = append(event.Documents, contracts.DocumentRef{Type: "reference_document", Number: source.ReferenceDocumentID})
	}
	if source.OrderID != "" {
		event.Documents = append(event.Documents, contracts.DocumentRef{Type: "sales_order", Number: source.OrderID})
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
		event.Lines = append(event.Lines, contracts.EconomicLine{LineID: lineID, ItemRef: line.ItemRef,
			Description: line.Description, Quantity: line.Quantity, Unit: line.Unit, UnitPrice: unitPrice,
			NetAmount: netAmount, Dimensions: cloneMap(line.Dimensions)})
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
	for _, field := range []struct {
		name   string
		source decimal.Decimal
		target *contracts.Money
	}{
		{"subtotal", source.Totals.Subtotal, &event.Totals.Subtotal},
		{"discount", source.Totals.Discount, &event.Totals.Discount},
		{"tax", source.Totals.Tax, &event.Totals.Tax},
		{"total", source.Totals.Total, &event.Totals.Total},
	} {
		money, err := contracts.NewMoney(field.source, source.Currency)
		if err != nil {
			return contracts.EconomicEvent{}, fmt.Errorf("normalization: %s: %w", field.name, err)
		}
		*field.target = money
	}
	return event, nil
}

func documentType(eventType string) string {
	if documentType, ok := sectors.LookupDocumentType(eventType); ok {
		return documentType
	}
	return "source"
}
