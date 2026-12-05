package reconciliation

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type SourceRecord struct {
	SourceRef  string          `json:"source_ref"`
	Amount     decimal.Decimal `json:"amount"`
	Currency   string          `json:"currency"`
	OccurredAt time.Time       `json:"occurred_at"`
}

type IntegrationRecord struct {
	EventID               string
	SourceRef             string
	Status                string
	Amount                decimal.Decimal
	Currency              string
	EngineStatus          string
	EngineEntryID         string
	EngineValue           decimal.Decimal
	EngineCurrency        string
	EngineEntryCount      int
	OccurredAt            time.Time
	HasUFISEvidence       bool
	DerivationOutcome     string
	DerivationRuleID      string
	DerivationRuleVersion string
	DerivationReasonCode  string
	KnowledgeReleaseID    string
	ExpectedChildCount    int
	PostingPolicy         string
	PostingSetStatus      string
	DerivedEvents         []DerivedRecord
}

type DerivedRecord struct {
	DerivedEventID        string
	SubIdempotencyKey     string
	Amount                decimal.Decimal
	Currency              string
	Status                string
	PostingStatus         string
	EngineEntryID         string
	EngineAmount          decimal.Decimal
	EngineCurrency        string
	EngineAmountPresent   bool
	EngineSubmissionCount int
	RuleID                string
	RuleVersion           string
	MappingVersion        string
	KnowledgeReleaseID    string
	PostingPolicy         string
	PostingSetStatus      string
	PostingLines          []PostingLine
}

type PostingLine struct {
	AccountID           string          `json:"AccountID"`
	PartnerID           *string         `json:"PartnerID"`
	CostCenterID        *string         `json:"CostCenterID"`
	ProjectID           *string         `json:"ProjectID"`
	SegmentID           *string         `json:"SegmentID"`
	BusinessUnitID      *string         `json:"BusinessUnitID"`
	TransactionAmount   decimal.Decimal `json:"TransactionAmount"`
	TransactionCurrency string          `json:"TransactionCurrency"`
	ExchangeRate        decimal.Decimal `json:"ExchangeRate,omitempty"`
	ExchangeRateSource  string          `json:"ExchangeRateSource,omitempty"`
	RateTimestamp       time.Time       `json:"RateTimestamp,omitempty"`
	FunctionalCurrency  string          `json:"FunctionalCurrency,omitempty"`
	FunctionalDebit     decimal.Decimal `json:"FunctionalDebit"`
	FunctionalCredit    decimal.Decimal `json:"FunctionalCredit"`
}

type RunRequest struct {
	RunID        uuid.UUID
	TenantID     string
	CompanyID    uuid.UUID
	SourceSystem string
	LedgerID     string
	PeriodStart  time.Time
	PeriodEnd    time.Time
	Currency     string
	Source       []SourceRecord
}

type Discrepancy struct {
	ID                 uuid.UUID
	EventID            string
	SourceRef          string
	Type               DiscrepancyType
	ExpectedAmount     *decimal.Decimal
	IntegrationAmount  *decimal.Decimal
	EngineAmount       *decimal.Decimal
	Currency           string
	IntegrationStatus  string
	EngineEntryID      string
	KnowledgeReleaseID string
	RuleVersion        string
	MappingVersion     string
	ExpectedChildCount int
	PostedChildCount   int
	PostingPolicy      string
	PostingSetStatus   string
	PostingDisposition string
}

type Run struct {
	ID                uuid.UUID
	Request           RunRequest
	SourceCount       int
	IntegrationCount  int
	PostedCount       int
	SourceAmount      decimal.Decimal
	IntegrationAmount decimal.Decimal
	EngineAmount      decimal.Decimal
	Discrepancies     []Discrepancy
	CreatedAt         time.Time
}
