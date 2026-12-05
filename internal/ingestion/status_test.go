package ingestion

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
)

type mockStatusStore struct {
	result StatusResult
	err    error
	got    StatusQuery
}

func (m *mockStatusStore) LookupStatus(_ context.Context, q StatusQuery) (StatusResult, error) {
	m.got = q
	return m.result, m.err
}

func TestStatusServiceLookupReturnsResult(t *testing.T) {
	store := &mockStatusStore{result: StatusResult{
		EventID: "evt-1", Status: contracts.StatusPosted, CorrelationID: "corr-1", PostedEntryID: "entry-1",
	}}
	svc, err := NewStatusService(store)
	if err != nil {
		t.Fatal(err)
	}
	companyID := uuid.New()
	got, err := svc.Lookup(context.Background(), StatusQuery{
		TenantID: "tenant-a", CompanyID: companyID, SourceSystem: "pos", EventID: "evt-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.EventID != "evt-1" || got.Status != contracts.StatusPosted || got.PostedEntryID != "entry-1" {
		t.Fatalf("unexpected result: %#v", got)
	}
	if store.got.TenantID != "tenant-a" || store.got.SourceSystem != "pos" || store.got.CompanyID != companyID {
		t.Fatalf("query not passed through: %#v", store.got)
	}
}

func TestStatusServiceHidesPostedEntryIDWhenNotPosted(t *testing.T) {
	store := &mockStatusStore{result: StatusResult{
		EventID: "evt-1", Status: contracts.StatusSubmitted, CorrelationID: "corr-1", PostedEntryID: "entry-should-not-leak",
	}}
	svc, _ := NewStatusService(store)
	got, err := svc.Lookup(context.Background(), StatusQuery{
		TenantID: "tenant-a", CompanyID: uuid.New(), SourceSystem: "pos", EventID: "evt-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.PostedEntryID != "" {
		t.Fatalf("posted_entry_id leaked for non-POSTED status: %#v", got)
	}
	if got.Status != contracts.StatusSubmitted {
		t.Fatalf("status changed unexpectedly: %#v", got)
	}
}

func TestStatusServiceRejectsInvalidQuery(t *testing.T) {
	svc, _ := NewStatusService(&mockStatusStore{})
	_, err := svc.Lookup(context.Background(), StatusQuery{TenantID: "", CompanyID: uuid.New(), SourceSystem: "pos", EventID: "e"})
	if !errors.Is(err, ErrInvalidInbound) {
		t.Fatalf("error = %v, want ErrInvalidInbound", err)
	}
}

func TestStatusServicePropagatesNotFound(t *testing.T) {
	svc, _ := NewStatusService(&mockStatusStore{err: ErrStatusNotFound})
	_, err := svc.Lookup(context.Background(), StatusQuery{TenantID: "t", CompanyID: uuid.New(), SourceSystem: "pos", EventID: "e"})
	if !errors.Is(err, ErrStatusNotFound) {
		t.Fatalf("error = %v, want ErrStatusNotFound", err)
	}
}
