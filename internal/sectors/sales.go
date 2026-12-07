package sectors

type UFISOutcome string

const (
	UFISOutcomeNoImpact UFISOutcome = "NO_FINANCIAL_IMPACT"
	UFISOutcomeSingle   UFISOutcome = "SINGLE_DERIVATION"
	UFISOutcomeMultiple UFISOutcome = "MULTIPLE_DERIVATIONS"
)

type EventDefinition struct {
	SourceSystem   string
	EventType      string
	SchemaVersion  string
	DocumentType   string
	RequireLines   bool
	UFISOutcome    UFISOutcome
	PostingPolicy  string
	ReversalPolicy string
}

type SectorDefinition struct {
	SectorID string
	Events   []EventDefinition
}

var salesSector = SectorDefinition{
	SectorID: "sales",
	Events: []EventDefinition{
		{SourceSystem: "pos", EventType: "commerce.sale.completed", SchemaVersion: "1.0", DocumentType: "sale", RequireLines: true, UFISOutcome: UFISOutcomeMultiple, PostingPolicy: "ATOMIC"},
		{SourceSystem: "pos", EventType: "commerce.return.completed", SchemaVersion: "1.0", DocumentType: "return", RequireLines: true, UFISOutcome: UFISOutcomeMultiple, PostingPolicy: "ATOMIC", ReversalPolicy: "COMPENSATE"},
		{SourceSystem: "pos", EventType: "commerce.proforma.issued", SchemaVersion: "1.0", DocumentType: "proforma", RequireLines: true, UFISOutcome: UFISOutcomeNoImpact},
		{SourceSystem: "sales", EventType: "sales.order.confirmed", SchemaVersion: "1.0", DocumentType: "sales_order", RequireLines: true, UFISOutcome: UFISOutcomeNoImpact},
		{SourceSystem: "sales", EventType: "sales.delivery.completed", SchemaVersion: "1.0", DocumentType: "sales_delivery", RequireLines: true, UFISOutcome: UFISOutcomeMultiple, PostingPolicy: "ATOMIC"},
		{SourceSystem: "sales", EventType: "sales.invoice.posted", SchemaVersion: "1.0", DocumentType: "sales_invoice", RequireLines: true, UFISOutcome: UFISOutcomeMultiple, PostingPolicy: "ATOMIC"},
		{SourceSystem: "sales", EventType: "sales.credit_note.issued", SchemaVersion: "1.0", DocumentType: "sales_credit_note", RequireLines: true, UFISOutcome: UFISOutcomeMultiple, PostingPolicy: "ATOMIC", ReversalPolicy: "REVERSE"},
		{SourceSystem: "sales", EventType: "sales.debit_note.issued", SchemaVersion: "1.0", DocumentType: "sales_debit_note", RequireLines: true, UFISOutcome: UFISOutcomeMultiple, PostingPolicy: "ATOMIC"},
		{SourceSystem: "sales", EventType: "sales.advance.received", SchemaVersion: "1.0", DocumentType: "sales_advance", RequireLines: false, UFISOutcome: UFISOutcomeMultiple, PostingPolicy: "ATOMIC"},
	},
}

func All() []SectorDefinition {
	return []SectorDefinition{salesSector}
}

func Lookup(eventType string) (EventDefinition, bool) {
	for _, sector := range All() {
		for _, event := range sector.Events {
			if event.EventType == eventType {
				return event, true
			}
		}
	}
	return EventDefinition{}, false
}

func LookupDocumentType(eventType string) (string, bool) {
	event, ok := Lookup(eventType)
	if !ok {
		return "", false
	}
	return event.DocumentType, true
}

func IsSalesEvent(eventType string) bool {
	event, ok := Lookup(eventType)
	return ok && event.SourceSystem == "sales"
}
