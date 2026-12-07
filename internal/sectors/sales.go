package sectors

type UFISOutcome string

const (
	UFISOutcomeNoImpact UFISOutcome = "NO_FINANCIAL_IMPACT"
	UFISOutcomeSingle   UFISOutcome = "SINGLE_DERIVATION"
	UFISOutcomeMultiple UFISOutcome = "MULTIPLE_DERIVATIONS"
)

type EventDefinition struct {
	SourceSystem     string
	EventType        string
	SchemaVersion    string
	DocumentType     string
	RequireLines     bool
	UFISOutcome      UFISOutcome
	PostingPolicy    string
	ReversalPolicy   string
	TransformerName  string
	ValidationPolicy ValidationPolicy
	Route            string
}

type SectorDefinition struct {
	SectorID string
	Events   []EventDefinition
}

var salesSector = SectorDefinition{
	SectorID: "sales",
	Events: []EventDefinition{
		{SourceSystem: "pos", EventType: "commerce.sale.completed", SchemaVersion: "1.0", DocumentType: "sale", RequireLines: true, UFISOutcome: UFISOutcomeMultiple, PostingPolicy: "ATOMIC", TransformerName: "pos.sale.completed", ValidationPolicy: ValidationPolicy{RequireLines: true}, Route: "JOURNAL_DRAFT"},
		{SourceSystem: "pos", EventType: "commerce.return.completed", SchemaVersion: "1.0", DocumentType: "return", RequireLines: true, UFISOutcome: UFISOutcomeMultiple, PostingPolicy: "ATOMIC", ReversalPolicy: "COMPENSATE", TransformerName: "pos.return.completed", ValidationPolicy: ValidationPolicy{RequireLines: true}, Route: "JOURNAL_DRAFT"},
		{SourceSystem: "pos", EventType: "commerce.proforma.issued", SchemaVersion: "1.0", DocumentType: "proforma", RequireLines: true, UFISOutcome: UFISOutcomeNoImpact, TransformerName: "pos.proforma.issued", ValidationPolicy: ValidationPolicy{RequireLines: true}, Route: "JOURNAL_DRAFT"},
		{SourceSystem: "sales", EventType: "sales.order.confirmed", SchemaVersion: "1.0", DocumentType: "sales_order", RequireLines: true, UFISOutcome: UFISOutcomeNoImpact, TransformerName: "sales.financial", ValidationPolicy: ValidationPolicy{RequireLines: true, RequireDocument: true, RequireCustomer: true, ProhibitSupplier: true}, Route: "JOURNAL_DRAFT"},
		{SourceSystem: "sales", EventType: "sales.delivery.completed", SchemaVersion: "1.0", DocumentType: "sales_delivery", RequireLines: true, UFISOutcome: UFISOutcomeMultiple, PostingPolicy: "ATOMIC", TransformerName: "sales.financial", ValidationPolicy: ValidationPolicy{RequireLines: true, RequireDocument: true, RequireCustomer: true, ProhibitSupplier: true}, Route: "JOURNAL_DRAFT"},
		{SourceSystem: "sales", EventType: "sales.invoice.posted", SchemaVersion: "1.0", DocumentType: "sales_invoice", RequireLines: true, UFISOutcome: UFISOutcomeMultiple, PostingPolicy: "ATOMIC", TransformerName: "sales.financial", ValidationPolicy: ValidationPolicy{RequireLines: true, RequireDocument: true, RequireCustomer: true, ProhibitSupplier: true}, Route: "JOURNAL_DRAFT"},
		{SourceSystem: "sales", EventType: "sales.credit_note.issued", SchemaVersion: "1.0", DocumentType: "sales_credit_note", RequireLines: true, UFISOutcome: UFISOutcomeMultiple, PostingPolicy: "ATOMIC", ReversalPolicy: "REVERSE", TransformerName: "sales.financial", ValidationPolicy: ValidationPolicy{RequireLines: true, RequireDocument: true, RequireCustomer: true, ProhibitSupplier: true}, Route: "JOURNAL_DRAFT"},
		{SourceSystem: "sales", EventType: "sales.debit_note.issued", SchemaVersion: "1.0", DocumentType: "sales_debit_note", RequireLines: true, UFISOutcome: UFISOutcomeMultiple, PostingPolicy: "ATOMIC", TransformerName: "sales.financial", ValidationPolicy: ValidationPolicy{RequireLines: true, RequireDocument: true, RequireCustomer: true, ProhibitSupplier: true}, Route: "JOURNAL_DRAFT"},
		{SourceSystem: "sales", EventType: "sales.advance.received", SchemaVersion: "1.0", DocumentType: "sales_advance", RequireLines: false, UFISOutcome: UFISOutcomeMultiple, PostingPolicy: "ATOMIC", TransformerName: "sales.financial", ValidationPolicy: ValidationPolicy{RequireDocument: true, RequireCustomer: true, ProhibitSupplier: true, RequirePositiveTotal: true}, Route: "JOURNAL_DRAFT"},
	},
}

type SalesModule struct{}

func NewSalesModule() *SalesModule { return &SalesModule{} }

func (*SalesModule) SectorID() string { return "sales" }

func (*SalesModule) EventDefinitions() []EventDefinition {
	return append([]EventDefinition(nil), salesSector.Events...)
}

func (*SalesModule) UFISRequirements() map[string]UFISRequirements {
	result := make(map[string]UFISRequirements)
	for _, event := range salesSector.Events {
		result[event.EventType] = UFISRequirements{
			Outcome:        event.UFISOutcome,
			PostingPolicy:  event.PostingPolicy,
			ReversalPolicy: event.ReversalPolicy,
		}
	}
	return result
}

func All() []SectorDefinition {
	registry, err := NewDefaultModuleRegistry()
	if err != nil {
		return nil
	}
	return registry.All()
}

func Lookup(eventType string) (EventDefinition, bool) {
	registry, err := NewDefaultModuleRegistry()
	if err != nil {
		return EventDefinition{}, false
	}
	return registry.Lookup(eventType)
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
