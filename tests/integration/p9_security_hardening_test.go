package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/osmai4603-collab/accountant_integration/internal/identity"
	orchestrationpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/orchestration"
	"github.com/osmai4603-collab/accountant_integration/tests/testsupport"
)

func TestP9IdentityResolverRejectsLedgerNotAllowedForConnectedSystem(t *testing.T) {
	fixture := testsupport.NewSaleFixture(t)
	store, err := orchestrationpostgres.NewIdentityMappingStore(fixture.Integration)
	if err != nil {
		t.Fatal(err)
	}
	resolver, err := identity.NewResolver(store)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	tenantContext, err := resolver.Resolve(
		ctx, fixture.SourceSystem, fixture.TenantID, fixture.CompanyID, fixture.LedgerID,
	)
	if err != nil || tenantContext.LedgerID != fixture.LedgerID {
		t.Fatalf("authorized ledger resolution = %#v, %v", tenantContext, err)
	}
	_, err = resolver.Resolve(
		ctx, fixture.SourceSystem, fixture.TenantID, fixture.CompanyID, "same-company-unapproved-ledger",
	)
	if !errors.Is(err, identity.ErrUnauthorizedSourceBinding) {
		t.Fatalf("same-tenant/company unauthorized ledger error = %v", err)
	}
}
