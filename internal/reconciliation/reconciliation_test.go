package reconciliation

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestReconcileClassifiesAllRequiredDiscrepancies(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	request := RunRequest{
		TenantID: "tenant-a", CompanyID: uuid.New(), SourceSystem: "pos", LedgerID: "primary",
		PeriodStart: now, PeriodEnd: now.Add(24 * time.Hour), Currency: "SAR",
		Source: []SourceRecord{
			{SourceRef: "missing", Amount: decimal.RequireFromString("1"), Currency: "SAR", OccurredAt: now},
			{SourceRef: "duplicate", Amount: decimal.RequireFromString("2"), Currency: "SAR", OccurredAt: now},
			{SourceRef: "duplicate", Amount: decimal.RequireFromString("2"), Currency: "SAR", OccurredAt: now},
			{SourceRef: "delayed", Amount: decimal.RequireFromString("3"), Currency: "SAR", OccurredAt: now},
			{SourceRef: "rejected", Amount: decimal.RequireFromString("4"), Currency: "SAR", OccurredAt: now},
			{SourceRef: "mismatch", Amount: decimal.RequireFromString("5"), Currency: "SAR", OccurredAt: now},
			{SourceRef: "matched", Amount: decimal.RequireFromString("6"), Currency: "SAR", OccurredAt: now},
		},
	}
	integration := []IntegrationRecord{
		{EventID: "e-duplicate", SourceRef: "duplicate", Status: "POSTED", Amount: decimal.RequireFromString("2"), Currency: "SAR", EngineStatus: "POSTED", EngineEntryID: "entry-d", EngineValue: decimal.RequireFromString("2"), EngineCurrency: "SAR", EngineEntryCount: 1},
		{EventID: "e-delayed", SourceRef: "delayed", Status: "RETRY_WAIT", Amount: decimal.RequireFromString("3"), Currency: "SAR"},
		{EventID: "e-rejected", SourceRef: "rejected", Status: "ENGINE_REJECTED", Amount: decimal.RequireFromString("4"), Currency: "SAR", EngineStatus: "ENGINE_REJECTED"},
		{EventID: "e-mismatch", SourceRef: "mismatch", Status: "POSTED", Amount: decimal.RequireFromString("5"), Currency: "SAR", EngineStatus: "POSTED", EngineEntryID: "entry-m", EngineValue: decimal.RequireFromString("5.25"), EngineCurrency: "SAR", EngineEntryCount: 1},
		{EventID: "e-matched", SourceRef: "matched", Status: "POSTED", Amount: decimal.RequireFromString("6"), Currency: "SAR", EngineStatus: "POSTED", EngineEntryID: "entry-ok", EngineValue: decimal.RequireFromString("6"), EngineCurrency: "SAR", EngineEntryCount: 1},
	}
	run := Reconcile(request, integration, now)
	got := map[string]DiscrepancyType{}
	for _, item := range run.Discrepancies {
		got[item.SourceRef] = item.Type
	}
	want := map[string]DiscrepancyType{
		"missing":   DiscrepancyMissing,
		"duplicate": DiscrepancyDuplicate,
		"delayed":   DiscrepancyDelayed,
		"rejected":  DiscrepancyRejected,
		"mismatch":  DiscrepancyValueMismatch,
	}
	for ref, class := range want {
		if got[ref] != class {
			t.Errorf("discrepancy %s = %q, want %q", ref, got[ref], class)
		}
	}
	if _, exists := got["matched"]; exists {
		t.Errorf("matched record was classified as %s", got["matched"])
	}
}

func TestResolutionRequiresActorReasonAndEvidence(t *testing.T) {
	request := RunRequest{}
	for _, fields := range [][3]string{{"", "reason", "proof"}, {"actor", "", "proof"}, {"actor", "reason", ""}} {
		if err := request.ValidateResolution(fields[0], fields[1], fields[2]); !errors.Is(err, ErrInvalidResolution) {
			t.Fatalf("ValidateResolution(%q,%q,%q) = %v, want ErrInvalidResolution", fields[0], fields[1], fields[2], err)
		}
	}
	if err := request.ValidateResolution("actor", "reviewed source report", "report-2026-12-01.pdf"); err != nil {
		t.Fatalf("valid resolution rejected: %v", err)
	}
}

func TestRunRequestRejectsOutOfPeriodAndCurrencyMismatch(t *testing.T) {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	request := RunRequest{TenantID: "tenant-a", CompanyID: uuid.New(), SourceSystem: "pos", LedgerID: "primary", Currency: "SAR",
		PeriodStart: start, PeriodEnd: start.Add(time.Hour), Source: []SourceRecord{{SourceRef: "s", Currency: "USD", OccurredAt: start}}}
	if !errors.Is(request.Validate(), ErrInvalidRequest) {
		t.Fatal("invalid source record was accepted")
	}
}
