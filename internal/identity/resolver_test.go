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
	resolver, _ := NewResolver(bindingStore{binding: TenantContext{TenantID: "tenant-a", CompanyID: company, SourceSystem: "pos"}})
	resolved, err := resolver.Resolve(context.Background(), "pos", "tenant-a", company, "ledger-1")
	if err != nil || resolved.LedgerID != "ledger-1" {
		t.Fatalf("Resolve() = %#v, %v", resolved, err)
	}
	_, err = resolver.Resolve(context.Background(), "pos", "tenant-a", uuid.New(), "ledger-1")
	if !errors.Is(err, ErrUnauthorizedSourceBinding) {
		t.Fatalf("unauthorized binding error = %v", err)
	}
}
