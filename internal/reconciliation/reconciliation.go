package reconciliation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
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
