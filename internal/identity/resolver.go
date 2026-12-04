package identity

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

var ErrUnauthorizedSourceBinding = errors.New("identity: source is not authorized for company")

type TenantContext struct {
	TenantID         string
	CompanyID        uuid.UUID
	LedgerID         string
	AllowedLedgerIDs []string
	SourceSystem     string
}

type ConnectedSystemStore interface {
	ActiveBinding(ctx context.Context, sourceSystem, tenantID string, companyID uuid.UUID) (TenantContext, error)
}

type IdentityResolver interface {
	Resolve(ctx context.Context, sourceSystem, tenantID string, companyID uuid.UUID, ledgerID string) (TenantContext, error)
}

type Resolver struct{ store ConnectedSystemStore }

func NewResolver(store ConnectedSystemStore) (*Resolver, error) {
	if store == nil {
		return nil, errors.New("identity: connected system store is required")
	}
	return &Resolver{store: store}, nil
}

func (r *Resolver) Resolve(ctx context.Context, sourceSystem, tenantID string, companyID uuid.UUID, ledgerID string) (TenantContext, error) {
	if r == nil || r.store == nil || sourceSystem == "" || tenantID == "" || companyID == uuid.Nil {
		return TenantContext{}, ErrUnauthorizedSourceBinding
	}
	resolved, err := r.store.ActiveBinding(ctx, sourceSystem, tenantID, companyID)
	if err != nil {
		if errors.Is(err, ErrUnauthorizedSourceBinding) {
			return TenantContext{}, err
		}
		return TenantContext{}, fmt.Errorf("identity: resolve connected system: %w", err)
	}
	if resolved.TenantID != tenantID || resolved.CompanyID != companyID || resolved.SourceSystem != sourceSystem {
		return TenantContext{}, ErrUnauthorizedSourceBinding
	}
	if ledgerID == "" {
		if len(resolved.AllowedLedgerIDs) != 1 {
			return TenantContext{}, ErrUnauthorizedSourceBinding
		}
		ledgerID = resolved.AllowedLedgerIDs[0]
	}
	for _, allowedLedgerID := range resolved.AllowedLedgerIDs {
		if ledgerID == allowedLedgerID {
			resolved.LedgerID = ledgerID
			return resolved, nil
		}
	}
	return TenantContext{}, ErrUnauthorizedSourceBinding
}
