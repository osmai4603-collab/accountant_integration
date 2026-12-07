package admin

import (
	"context"
	"github.com/shopspring/decimal"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/reconciliation"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
)

func TestServiceCreateReconciliation_DirectWithoutHTTP(t *testing.T) {
	company := uuid.New()
	events := &fakeEventStore{}
	replay := &fakeReplayRunner{}
	audit := &fakeAuditStore{}
	verifier, err := security.NewVerifier([]byte("01234567890123456789012345678901"))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(Dependencies{
		Events:         events,
		Replay:         replay,
		Reconciliation: fakeReconciliationRunner{},
		Discrepancies:  &fakeDiscrepancyResolver{},
		Audit:          audit,
		Verifier:       verifier,
	})
	if err != nil {
		t.Fatal(err)
	}

	principal := security.ActorPrincipal{ActorID: "admin-1", TenantID: "tenant-a", CompanyIDs: []uuid.UUID{company}, Roles: []security.Role{security.RoleConfigAdmin}}
	res, err := svc.CreateReconciliation(context.Background(), principal, "corr-1", CreateReconciliationRequest{
		CompanyID:    company,
		SourceSystem: "pos",
		LedgerID:     "ledger-1",
		PeriodStart:  time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		PeriodEnd:    time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
		Currency:     "SAR",
		Source:       []reconciliation.SourceRecord{{SourceRef: "r1", Amount: decimal.NewFromInt(100), Currency: "SAR", OccurredAt: time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)}},
	})
	if err != nil {
		t.Fatalf("CreateReconciliation: %v", err)
	}
	if res.RunID == uuid.Nil {
		t.Fatalf("expected run id, got %+v", res)
	}
	if len(audit.records) == 0 || audit.records[0].Action != "RECONCILIATION_RUN_REQUESTED" {
		t.Fatalf("expected audit record, got %#v", audit.records)
	}
}

func TestServiceReplayEvent_DeniesWithoutRoleWithoutHTTP(t *testing.T) {
	company := uuid.New()
	audit := &fakeAuditStore{}
	verifier, err := security.NewVerifier([]byte("01234567890123456789012345678901"))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(Dependencies{
		Events: &fakeEventStore{event: EventSummary{EventID: "evt-1", Status: "FAILED"}}, Replay: &fakeReplayRunner{}, Reconciliation: fakeReconciliationRunner{},
		Discrepancies: &fakeDiscrepancyResolver{}, Audit: audit, Verifier: verifier,
	})
	if err != nil {
		t.Fatal(err)
	}
	principal := security.ActorPrincipal{ActorID: "u1", TenantID: "tenant-a", CompanyIDs: []uuid.UUID{company}, Roles: []security.Role{security.RoleReadOnlyAudit}}
	err = svc.ReplayEvent(context.Background(), principal, "corr-1", ReplayEventRequest{CompanyID: company, EventID: "evt-1", Reason: "test"})
	if err == nil {
		t.Fatal("expected error")
	}
	var se *ServiceError
	if !errorsAs(err, &se) || se.Code != "FORBIDDEN" {
		t.Fatalf("expected forbidden service error, got %v", err)
	}
	if len(audit.records) == 0 || audit.records[0].Action != "AUTHORIZATION_DENIED" {
		t.Fatalf("expected denial audit, got %#v", audit.records)
	}
}

func errorsAs(err error, target **ServiceError) bool {
	se, ok := err.(*ServiceError)
	if !ok {
		return false
	}
	*target = se
	return true
}
