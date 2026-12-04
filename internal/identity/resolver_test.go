package identity

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

type bindingStore struct {
	binding TenantContext
	err     error
}

func (s bindingStore) ActiveBinding(context.Context, string, string, uuid.UUID) (TenantContext, error) {
	return s.binding, s.err
}

func TestResolverUsesAndChecksTrustedBinding(t *testing.T) {
	company := uuid.New()
	resolver, _ := NewResolver(bindingStore{binding: TenantContext{
		TenantID: "tenant-a", CompanyID: company, SourceSystem: "pos", AllowedLedgerIDs: []string{"ledger-1"},
	}})
	resolved, err := resolver.Resolve(context.Background(), "pos", "tenant-a", company, "ledger-1")
	if err != nil || resolved.LedgerID != "ledger-1" {
		t.Fatalf("Resolve() = %#v, %v", resolved, err)
	}
	_, err = resolver.Resolve(context.Background(), "pos", "tenant-a", uuid.New(), "ledger-1")
	if !errors.Is(err, ErrUnauthorizedSourceBinding) {
		t.Fatalf("unauthorized binding error = %v", err)
	}
	_, err = resolver.Resolve(context.Background(), "pos", "tenant-a", company, "ledger-2")
	if !errors.Is(err, ErrUnauthorizedSourceBinding) {
		t.Fatalf("unauthorized ledger error = %v", err)
	}
}

func TestResolverUsesOnlyUnambiguousAuthorizedDefaultLedger(t *testing.T) {
	company := uuid.New()
	tests := []struct {
		name       string
		ledgers    []string
		wantLedger string
		wantErr    bool
	}{
		{name: "one allowed ledger", ledgers: []string{"ledger-1"}, wantLedger: "ledger-1"},
		{name: "no configured ledgers", wantErr: true},
		{name: "ambiguous default", ledgers: []string{"ledger-1", "ledger-2"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resolver, err := NewResolver(bindingStore{binding: TenantContext{
				TenantID: "tenant-a", CompanyID: company, SourceSystem: "pos", AllowedLedgerIDs: tt.ledgers,
			}})
			if err != nil {
				t.Fatal(err)
			}
			resolved, err := resolver.Resolve(context.Background(), "pos", "tenant-a", company, "")
			if tt.wantErr {
				if !errors.Is(err, ErrUnauthorizedSourceBinding) {
					t.Fatalf("Resolve() error = %v, want unauthorized binding", err)
				}
				return
			}
			if err != nil || resolved.LedgerID != tt.wantLedger {
				t.Fatalf("Resolve() = %#v, %v", resolved, err)
			}
		})
	}
}
