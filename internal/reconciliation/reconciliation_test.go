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

func TestReconcileUFISCompleteZeroAndMissingEvidence(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	request := ufisTestRequest(now, "no-impact")
	parent := IntegrationRecord{
		EventID: "parent-no-impact", SourceRef: "no-impact", Status: "NO_FINANCIAL_IMPACT",
		HasUFISEvidence: true, DerivationOutcome: "NO_FINANCIAL_IMPACT",
		DerivationRuleID: "rule-1", DerivationRuleVersion: "1",
		DerivationReasonCode: "NOT_RECOGNIZED", KnowledgeReleaseID: uuid.NewString(),
	}
	if run := Reconcile(request, []IntegrationRecord{parent}, now); len(run.Discrepancies) != 0 {
		t.Fatalf("evidence-backed zero impact produced discrepancies: %#v", run.Discrepancies)
	}

	parent.Status = "PROCESSING"
	run := Reconcile(request, []IntegrationRecord{parent}, now)
	if len(run.Discrepancies) != 1 || run.Discrepancies[0].Type != DiscrepancyPending {
		t.Fatalf("persisted no-impact evidence before parent transition classified as %#v", run.Discrepancies)
	}

	parent.Status = "NO_FINANCIAL_IMPACT"
	parent.DerivationReasonCode = ""
	run = Reconcile(request, []IntegrationRecord{parent}, now)
	if len(run.Discrepancies) != 1 || run.Discrepancies[0].Type != DiscrepancyUnsubstantiatedNoImpact {
		t.Fatalf("missing no-impact evidence classified as %#v", run.Discrepancies)
	}
}

func TestReconcileUFISCompleteNMatchesSemanticChildren(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	parent := ufisParent("parent-n", "complete-n", "POSTED", "ATOMIC", "POSTED", 5)
	for i := 0; i < 5; i++ {
		parent.DerivedEvents = append(parent.DerivedEvents, postedDerivedRecord(i))
	}
	run := Reconcile(ufisTestRequest(now, "complete-n"), []IntegrationRecord{parent}, now)
	if len(run.Discrepancies) != 0 {
		t.Fatalf("complete N-event posting produced discrepancies: %#v", run.Discrepancies)
	}
	if run.PostedCount != 5 {
		t.Fatalf("posted count = %d, want 5", run.PostedCount)
	}
}

func TestReconcileUFISPartialIndependentPostingIsPolicyAware(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	parent := ufisParent("parent-partial", "partial", "PARTIALLY_POSTED", "INDEPENDENT", "PARTIALLY_POSTED", 5)
	for i := 0; i < 5; i++ {
		child := postedDerivedRecord(i)
		if i >= 3 {
			child.Status = "PENDING"
			child.PostingStatus = "PENDING"
			child.EngineEntryID = ""
			child.PostingLines = nil
		}
		parent.DerivedEvents = append(parent.DerivedEvents, child)
	}
	run := Reconcile(ufisTestRequest(now, "partial"), []IntegrationRecord{parent}, now)
	if len(run.Discrepancies) != 1 {
		t.Fatalf("partial N-event discrepancies = %#v, want one partial mismatch", run.Discrepancies)
	}
	item := run.Discrepancies[0]
	if item.Type != DiscrepancyPartialNEventMismatch || item.ExpectedChildCount != 5 ||
		item.PostedChildCount != 3 || item.PostingDisposition != "EXPECTED_PARTIAL" {
		t.Fatalf("partial mismatch = %#v", item)
	}
}

func TestReconcileUFISPendingAndDeferredAreNotMissing(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, status := range []struct {
		posting string
		child   string
		want    DiscrepancyType
	}{
		{posting: "DEFERRED", child: "DEFERRED", want: DiscrepancyDeferred},
		{posting: "PENDING", child: "PENDING", want: DiscrepancyPending},
	} {
		parent := ufisParent("parent-"+status.posting, status.posting, "PROCESSING", "ATOMIC", "PENDING", 1)
		child := postedDerivedRecord(0)
		child.Status = status.child
		child.PostingStatus = status.posting
		child.EngineEntryID = ""
		child.PostingLines = nil
		parent.DerivedEvents = []DerivedRecord{child}
		run := Reconcile(ufisTestRequest(now, status.posting), []IntegrationRecord{parent}, now)
		if len(run.Discrepancies) != 1 || run.Discrepancies[0].Type != status.want {
			t.Errorf("%s classified as %#v, want %s", status.posting, run.Discrepancies, status.want)
		}
	}
}

func TestReconcileUFISPostedChildValidatesAccountsDimensionsAndAmount(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name   string
		mutate func(*DerivedRecord)
	}{
		{name: "account", mutate: func(child *DerivedRecord) { child.PostingLines[1].AccountID = "" }},
		{name: "dimension", mutate: func(child *DerivedRecord) {
			other := "department-b"
			child.PostingLines[1].PartnerID = &other
		}},
		{name: "amount", mutate: func(child *DerivedRecord) { child.PostingLines[0].TransactionAmount = decimal.NewFromInt(21) }},
		{name: "currency", mutate: func(child *DerivedRecord) { child.PostingLines[0].TransactionCurrency = "USD" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			parent := ufisParent("parent-invalid", "invalid", "POSTED", "ATOMIC", "POSTED", 1)
			child := postedDerivedRecord(0)
			test.mutate(&child)
			parent.DerivedEvents = []DerivedRecord{child}
			run := Reconcile(ufisTestRequest(now, "invalid"), []IntegrationRecord{parent}, now)
			if len(run.Discrepancies) != 1 || run.Discrepancies[0].Type != DiscrepancyValueMismatch {
				t.Fatalf("invalid %s evidence classified as %#v", test.name, run.Discrepancies)
			}
		})
	}
}

func ufisTestRequest(now time.Time, ref string) RunRequest {
	return RunRequest{
		TenantID: "tenant-a", CompanyID: uuid.New(), SourceSystem: "pos", LedgerID: "primary",
		PeriodStart: now, PeriodEnd: now.Add(time.Hour), Currency: "SAR",
		Source: []SourceRecord{{SourceRef: ref, Amount: decimal.NewFromInt(100), Currency: "SAR", OccurredAt: now}},
	}
}

func ufisParent(eventID, ref, status, policy, setStatus string, expected int) IntegrationRecord {
	return IntegrationRecord{
		EventID: eventID, SourceRef: ref, Status: status, HasUFISEvidence: true,
		ExpectedChildCount: expected, PostingPolicy: policy, PostingSetStatus: setStatus,
	}
}

func postedDerivedRecord(seq int) DerivedRecord {
	dimension := "department-a"
	return DerivedRecord{
		DerivedEventID: uuid.NewString(), SubIdempotencyKey: "semantic-key-" + string(rune('a'+seq)),
		Amount: decimal.NewFromInt(20), Currency: "SAR", Status: "POSTED",
		PostingStatus: "POSTED", EngineEntryID: uuid.NewString(), EngineAmount: decimal.NewFromInt(20),
		EngineCurrency: "SAR", EngineAmountPresent: true,
		PostingLines: []PostingLine{
			{AccountID: uuid.NewString(), PartnerID: &dimension, TransactionAmount: decimal.NewFromInt(20),
				TransactionCurrency: "SAR", FunctionalDebit: decimal.NewFromInt(20)},
			{AccountID: uuid.NewString(), PartnerID: &dimension, TransactionAmount: decimal.NewFromInt(20),
				TransactionCurrency: "SAR", FunctionalCredit: decimal.NewFromInt(20)},
		},
	}
}
