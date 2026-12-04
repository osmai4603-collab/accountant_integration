package reconciliation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type DiscrepancyType string

const (
	DiscrepancyMissing                 DiscrepancyType = "MISSING"
	DiscrepancyDuplicate               DiscrepancyType = "DUPLICATE"
	DiscrepancyDelayed                 DiscrepancyType = "DELAYED"
	DiscrepancyRejected                DiscrepancyType = "REJECTED"
	DiscrepancyValueMismatch           DiscrepancyType = "VALUE_MISMATCH"
	DiscrepancyDeferred                DiscrepancyType = "DEFERRED"
	DiscrepancyPending                 DiscrepancyType = "PENDING"
	DiscrepancyUnsubstantiatedNoImpact DiscrepancyType = "UNSUBSTANTIATED_NO_IMPACT"
	DiscrepancyPartialNEventMismatch   DiscrepancyType = "PARTIAL_N_EVENT_MISMATCH"
)

var (
	ErrInvalidRequest      = errors.New("reconciliation: invalid run request")
	ErrInvalidResolution   = errors.New("reconciliation: actor, reason, and evidence reference are required")
	ErrDiscrepancyNotFound = errors.New("reconciliation: discrepancy not found or already resolved")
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

type Store interface {
	LoadIntegrationRecords(context.Context, RunRequest) ([]IntegrationRecord, error)
	SaveRun(context.Context, Run) error
	ResolveDiscrepancy(context.Context, string, uuid.UUID, uuid.UUID, string, string, string) error
}

type Engine struct{ store Store }

func NewEngine(store Store) (*Engine, error) {
	if store == nil {
		return nil, errors.New("reconciliation: store is required")
	}
	return &Engine{store: store}, nil
}

func (e *Engine) Run(ctx context.Context, request RunRequest) (Run, error) {
	if err := request.Validate(); err != nil {
		return Run{}, err
	}
	integration, err := e.store.LoadIntegrationRecords(ctx, request)
	if err != nil {
		return Run{}, err
	}
	run := Reconcile(request, integration, time.Now().UTC())
	if err := e.store.SaveRun(ctx, run); err != nil {
		return Run{}, err
	}
	return run, nil
}

func (r RunRequest) Validate() error {
	if strings.TrimSpace(r.TenantID) == "" || r.CompanyID == uuid.Nil || strings.TrimSpace(r.SourceSystem) == "" || strings.TrimSpace(r.LedgerID) == "" ||
		r.PeriodStart.IsZero() || r.PeriodEnd.IsZero() || !r.PeriodStart.Before(r.PeriodEnd) || strings.TrimSpace(r.Currency) == "" {
		return ErrInvalidRequest
	}
	for _, record := range r.Source {
		if strings.TrimSpace(record.SourceRef) == "" || record.Currency != r.Currency || record.OccurredAt.Before(r.PeriodStart) || !record.OccurredAt.Before(r.PeriodEnd) {
			return fmt.Errorf("%w: source rows need a reference, matching currency, and period timestamp", ErrInvalidRequest)
		}
	}
	return nil
}

func (r RunRequest) ValidateResolution(actor, reason, evidence string) error {
	if strings.TrimSpace(actor) == "" || strings.TrimSpace(reason) == "" || strings.TrimSpace(evidence) == "" {
		return ErrInvalidResolution
	}
	return nil
}

func Reconcile(request RunRequest, integration []IntegrationRecord, now time.Time) Run {
	runID := request.RunID
	if runID == uuid.Nil {
		runID = uuid.New()
	}
	run := Run{ID: runID, Request: request, SourceCount: len(request.Source), IntegrationCount: len(integration), CreatedAt: now}
	sourceByRef := make(map[string][]SourceRecord, len(request.Source))
	integrationByRef := make(map[string][]IntegrationRecord, len(integration))
	for _, row := range request.Source {
		sourceByRef[row.SourceRef] = append(sourceByRef[row.SourceRef], row)
		run.SourceAmount = run.SourceAmount.Add(row.Amount)
	}
	for _, row := range integration {
		integrationByRef[row.SourceRef] = append(integrationByRef[row.SourceRef], row)
		if row.HasUFISEvidence {
			for _, child := range row.DerivedEvents {
				if child.Currency == request.Currency {
					run.IntegrationAmount = run.IntegrationAmount.Add(child.Amount)
				}
				if confirmedPosted(child) {
					run.PostedCount++
					engineAmount := child.EngineAmount
					if !child.EngineAmountPresent {
						engineAmount = child.Amount
					}
					run.EngineAmount = run.EngineAmount.Add(engineAmount)
				}
			}
		} else if row.Currency == request.Currency {
			run.IntegrationAmount = run.IntegrationAmount.Add(row.Amount)
		}
		if !row.HasUFISEvidence && row.EngineStatus == "POSTED" && row.EngineEntryID != "" {
			run.PostedCount++
			run.EngineAmount = run.EngineAmount.Add(row.EngineValue)
		}
	}

	for sourceRef, sources := range sourceByRef {
		integrations := integrationByRef[sourceRef]
		if len(sources) > 1 || len(integrations) > 1 {
			run.Discrepancies = append(run.Discrepancies, discrepancyFor(sourceRef, sources[0], firstIntegration(integrations), DiscrepancyDuplicate))
			continue
		}
		if len(integrations) == 0 {
			run.Discrepancies = append(run.Discrepancies, discrepancyFor(sourceRef, sources[0], IntegrationRecord{}, DiscrepancyMissing))
			continue
		}
		row := integrations[0]
		if row.HasUFISEvidence {
			run.Discrepancies = append(run.Discrepancies, reconcileUFIS(sourceRef, sources[0], row)...)
			continue
		}
		if row.EngineEntryCount > 1 {
			run.Discrepancies = append(run.Discrepancies, discrepancyFor(sourceRef, sources[0], row, DiscrepancyDuplicate))
			continue
		}
		if isRejected(row.Status) || isRejected(row.EngineStatus) {
			run.Discrepancies = append(run.Discrepancies, discrepancyFor(sourceRef, sources[0], row, DiscrepancyRejected))
			continue
		}
		if row.Status != "POSTED" || row.EngineStatus != "POSTED" || row.EngineEntryID == "" {
			run.Discrepancies = append(run.Discrepancies, discrepancyFor(sourceRef, sources[0], row, DiscrepancyDelayed))
			continue
		}
		if row.Currency != sources[0].Currency || row.EngineCurrency != sources[0].Currency ||
			!row.Amount.Equal(sources[0].Amount) || !row.EngineValue.Equal(sources[0].Amount) {
			run.Discrepancies = append(run.Discrepancies, discrepancyFor(sourceRef, sources[0], row, DiscrepancyValueMismatch))
		}
	}
	for sourceRef, integrations := range integrationByRef {
		if _, exists := sourceByRef[sourceRef]; !exists {
			run.Discrepancies = append(run.Discrepancies, discrepancyFor(sourceRef, SourceRecord{}, firstIntegration(integrations), DiscrepancyMissing))
		}
	}
	return run
}

func reconcileUFIS(ref string, source SourceRecord, parent IntegrationRecord) []Discrepancy {
	if parent.Status == "NO_FINANCIAL_IMPACT" {
		if parent.DerivationOutcome == "NO_FINANCIAL_IMPACT" &&
			parent.DerivationRuleID != "" && parent.DerivationRuleVersion != "" &&
			parent.DerivationReasonCode != "" && parent.KnowledgeReleaseID != "" &&
			parent.ExpectedChildCount == 0 && len(parent.DerivedEvents) == 0 {
			return nil
		}
		return []Discrepancy{ufisDiscrepancy(ref, source, parent, DiscrepancyUnsubstantiatedNoImpact, DerivedRecord{})}
	}
	if parent.DerivationOutcome == "NO_FINANCIAL_IMPACT" {
		if parent.Status == "PROCESSING" || parent.Status == "QUEUED" || parent.Status == "ACCEPTED" || parent.Status == "SUBMITTED" {
			return []Discrepancy{ufisDiscrepancy(ref, source, parent, DiscrepancyPending, DerivedRecord{})}
		}
		return []Discrepancy{ufisDiscrepancy(ref, source, parent, DiscrepancyValueMismatch, DerivedRecord{})}
	}

	expected := parent.ExpectedChildCount
	if expected == 0 {
		expected = len(parent.DerivedEvents)
	}
	if len(parent.DerivedEvents) == 0 {
		switch parent.Status {
		case "DEFERRED":
			return []Discrepancy{ufisDiscrepancy(ref, source, parent, DiscrepancyDeferred, DerivedRecord{})}
		case "PENDING", "PROCESSING", "QUEUED", "ACCEPTED", "SUBMITTED":
			return []Discrepancy{ufisDiscrepancy(ref, source, parent, DiscrepancyPending, DerivedRecord{})}
		}
	}
	if expected == 0 {
		return []Discrepancy{ufisDiscrepancy(ref, source, parent, DiscrepancyMissing, DerivedRecord{})}
	}

	seen := make(map[string]struct{}, len(parent.DerivedEvents))
	posted := 0
	var findings []Discrepancy
	for _, child := range parent.DerivedEvents {
		if child.SubIdempotencyKey == "" {
			findings = append(findings, ufisDiscrepancy(ref, source, parent, DiscrepancyValueMismatch, child))
			continue
		}
		if _, exists := seen[child.SubIdempotencyKey]; exists || child.EngineSubmissionCount > 1 {
			findings = append(findings, ufisDiscrepancy(ref, source, parent, DiscrepancyDuplicate, child))
			continue
		}
		seen[child.SubIdempotencyKey] = struct{}{}
		if child.PostingStatus == "POSTED" && child.EngineEntryID != "" && child.Status != "POSTED" {
			findings = append(findings, ufisDiscrepancy(ref, source, parent, DiscrepancyValueMismatch, child))
			continue
		}
		if confirmedPosted(child) {
			posted++
			if !postedChildMatches(child) {
				findings = append(findings, ufisDiscrepancy(ref, source, parent, DiscrepancyValueMismatch, child))
			}
			continue
		}
	}
	if len(parent.DerivedEvents) > expected {
		findings = append(findings, ufisDiscrepancy(ref, source, parent, DiscrepancyDuplicate, DerivedRecord{}))
		return findings
	}
	if posted > 0 && (posted < expected || len(parent.DerivedEvents) < expected) {
		item := ufisDiscrepancy(ref, source, parent, DiscrepancyPartialNEventMismatch, DerivedRecord{})
		item.PostedChildCount = posted
		switch {
		case parent.PostingPolicy == "INDEPENDENT" && parent.Status == "PARTIALLY_POSTED" && parent.PostingSetStatus == "PARTIALLY_POSTED":
			item.PostingDisposition = "EXPECTED_PARTIAL"
		case parent.PostingPolicy == "ATOMIC":
			item.PostingDisposition = "ATOMIC_POLICY_VIOLATION"
		default:
			item.PostingDisposition = "PARENT_STATE_OR_POLICY_MISMATCH"
		}
		findings = append(findings, item)
		return findings
	}
	if len(parent.DerivedEvents) < expected {
		findings = append(findings, ufisDiscrepancy(ref, source, parent, DiscrepancyMissing, DerivedRecord{}))
		for _, child := range parent.DerivedEvents {
			if child.PostingStatus == "DEFERRED" || child.Status == "DEFERRED" {
				findings = append(findings, ufisDiscrepancy(ref, source, parent, DiscrepancyDeferred, child))
			} else if child.Status == "FAILED" || child.Status == "REVERSED" || child.PostingStatus == "FAILED" {
				findings = append(findings, ufisDiscrepancy(ref, source, parent, DiscrepancyRejected, child))
			} else if !confirmedPosted(child) {
				findings = append(findings, ufisDiscrepancy(ref, source, parent, DiscrepancyPending, child))
			}
		}
		return findings
	}
	if posted == expected {
		return findings
	}
	for _, child := range parent.DerivedEvents {
		if child.PostingStatus == "POSTED" && child.EngineEntryID != "" && child.Status != "POSTED" {
			continue
		}
		if child.PostingStatus == "DEFERRED" || child.Status == "DEFERRED" {
			findings = append(findings, ufisDiscrepancy(ref, source, parent, DiscrepancyDeferred, child))
		} else if child.Status == "FAILED" || child.Status == "REVERSED" || child.PostingStatus == "FAILED" {
			findings = append(findings, ufisDiscrepancy(ref, source, parent, DiscrepancyRejected, child))
		} else {
			findings = append(findings, ufisDiscrepancy(ref, source, parent, DiscrepancyPending, child))
		}
	}
	return findings
}

func postedChildMatches(child DerivedRecord) bool {
	if !child.Amount.Equal(child.EngineAmount) && child.EngineAmountPresent {
		return false
	}
	if child.Currency == "" || child.EngineCurrency != "" && child.Currency != child.EngineCurrency {
		return false
	}
	if len(child.PostingLines) < 2 {
		return false
	}
	transactionDebit, transactionCredit := decimal.Zero, decimal.Zero
	functionalDebit, functionalCredit := decimal.Zero, decimal.Zero
	var dimensions [5]*string
	dimensionsSet := false
	accounts := make(map[string]struct{}, len(child.PostingLines))
	for _, line := range child.PostingLines {
		if strings.TrimSpace(line.AccountID) == "" || line.TransactionCurrency != child.Currency ||
			!line.TransactionAmount.IsPositive() {
			return false
		}
		if !line.ExchangeRate.IsZero() && (line.ExchangeRate.IsNegative() || line.TransactionCurrency == "" ||
			(line.FunctionalCurrency != "" && strings.TrimSpace(line.ExchangeRateSource) == "")) {
			return false
		}
		accounts[line.AccountID] = struct{}{}
		switch {
		case line.FunctionalDebit.IsPositive() && line.FunctionalCredit.IsZero():
			transactionDebit = transactionDebit.Add(line.TransactionAmount)
			functionalDebit = functionalDebit.Add(line.FunctionalDebit)
		case line.FunctionalCredit.IsPositive() && line.FunctionalDebit.IsZero():
			transactionCredit = transactionCredit.Add(line.TransactionAmount)
			functionalCredit = functionalCredit.Add(line.FunctionalCredit)
		default:
			return false
		}
		current := [5]*string{line.PartnerID, line.CostCenterID, line.ProjectID, line.SegmentID, line.BusinessUnitID}
		if !dimensionsSet {
			dimensions, dimensionsSet = current, true
		} else if !sameDimensions(dimensions, current) {
			return false
		}
	}
	return len(accounts) > 1 &&
		transactionDebit.Equal(child.Amount.Abs()) && transactionCredit.Equal(child.Amount.Abs()) &&
		functionalDebit.Equal(functionalCredit)
}

func sameDimensions(a, b [5]*string) bool {
	for i := range a {
		if (a[i] == nil) != (b[i] == nil) {
			return false
		}
		if a[i] != nil && *a[i] != *b[i] {
			return false
		}
	}
	return true
}

func ufisDiscrepancy(ref string, source SourceRecord, parent IntegrationRecord, class DiscrepancyType, child DerivedRecord) Discrepancy {
	d := discrepancyFor(ref, source, IntegrationRecord{
		EventID: parent.EventID, SourceRef: parent.SourceRef, Status: parent.Status,
		Amount: child.Amount, Currency: child.Currency, EngineStatus: child.PostingStatus,
		EngineEntryID: child.EngineEntryID, EngineValue: child.EngineAmount,
	}, class)
	d.KnowledgeReleaseID = child.KnowledgeReleaseID
	d.RuleVersion = child.RuleVersion
	d.MappingVersion = child.MappingVersion
	if child.DerivedEventID == "" {
		for _, row := range parent.DerivedEvents {
			if d.KnowledgeReleaseID == "" {
				d.KnowledgeReleaseID = row.KnowledgeReleaseID
			}
			if d.RuleVersion == "" {
				d.RuleVersion = row.RuleVersion
			}
			if d.MappingVersion == "" {
				d.MappingVersion = row.MappingVersion
			}
		}
	}
	if d.KnowledgeReleaseID == "" {
		d.KnowledgeReleaseID = parent.KnowledgeReleaseID
	}
	if d.RuleVersion == "" {
		d.RuleVersion = parent.DerivationRuleVersion
	}
	d.ExpectedChildCount = parent.ExpectedChildCount
	if d.ExpectedChildCount == 0 {
		d.ExpectedChildCount = len(parent.DerivedEvents)
	}
	d.PostedChildCount = 0
	for _, row := range parent.DerivedEvents {
		if confirmedPosted(row) {
			d.PostedChildCount++
		}
	}
	d.PostingPolicy = parent.PostingPolicy
	d.PostingSetStatus = parent.PostingSetStatus
	return d
}

func confirmedPosted(child DerivedRecord) bool {
	return child.Status == "POSTED" && child.PostingStatus == "POSTED" && child.EngineEntryID != ""
}

func firstIntegration(rows []IntegrationRecord) IntegrationRecord {
	if len(rows) == 0 {
		return IntegrationRecord{}
	}
	return rows[0]
}

func discrepancyFor(ref string, source SourceRecord, integration IntegrationRecord, class DiscrepancyType) Discrepancy {
	d := Discrepancy{ID: uuid.New(), EventID: integration.EventID, SourceRef: ref,
		Type: class, Currency: source.Currency, IntegrationStatus: integration.Status,
		EngineEntryID: integration.EngineEntryID}
	if source.Currency == "" {
		d.Currency = integration.Currency
	}
	if source.SourceRef != "" {
		expected := source.Amount
		d.ExpectedAmount = &expected
	}
	if integration.SourceRef != "" {
		actual := integration.Amount
		d.IntegrationAmount = &actual
		engine := integration.EngineValue
		d.EngineAmount = &engine
	}
	return d
}

func isRejected(status string) bool {
	switch status {
	case "REJECTED", "TERMINAL_FAILED", "ENGINE_REJECTED":
		return true
	default:
		return false
	}
}
