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
	DiscrepancyMissing       DiscrepancyType = "MISSING"
	DiscrepancyDuplicate     DiscrepancyType = "DUPLICATE"
	DiscrepancyDelayed       DiscrepancyType = "DELAYED"
	DiscrepancyRejected      DiscrepancyType = "REJECTED"
	DiscrepancyValueMismatch DiscrepancyType = "VALUE_MISMATCH"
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
	EventID          string
	SourceRef        string
	Status           string
	Amount           decimal.Decimal
	Currency         string
	EngineStatus     string
	EngineEntryID    string
	EngineValue      decimal.Decimal
	EngineCurrency   string
	EngineEntryCount int
	OccurredAt       time.Time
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
	ID                uuid.UUID
	EventID           string
	SourceRef         string
	Type              DiscrepancyType
	ExpectedAmount    *decimal.Decimal
	IntegrationAmount *decimal.Decimal
	EngineAmount      *decimal.Decimal
	Currency          string
	IntegrationStatus string
	EngineEntryID     string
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
		if row.Currency == request.Currency {
			run.IntegrationAmount = run.IntegrationAmount.Add(row.Amount)
		}
		if row.EngineStatus == "POSTED" && row.EngineEntryID != "" {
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
