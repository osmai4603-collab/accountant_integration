package orchestration

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/identity"
	"github.com/osmai4603-collab/accountant_integration/internal/normalization"
	"github.com/osmai4603-collab/accountant_integration/internal/routing"
	"github.com/osmai4603-collab/accountant_integration/internal/validation"
)

type preparationFailure func(context.Context, WorkItem, string, string, string) error

func prepareClaimed(
	ctx context.Context,
	item WorkItem,
	normalizer normalization.Normalizer,
	validator validation.Validator,
	canonicalStore interface{},
	identityResolver identity.IdentityResolver,
	selector routing.RouteSelector,
	fail preparationFailure,
) (contracts.EconomicEvent, identity.TenantContext, routing.ProcessingRoute, bool, error) {
	canonical, err := normalizer.Normalize(ctx, item.Envelope)
	if err != nil {
		if ctx.Err() != nil {
			return contracts.EconomicEvent{}, identity.TenantContext{}, "", false, ctx.Err()
		}
		return contracts.EconomicEvent{}, identity.TenantContext{}, "", true, fail(ctx, item, "NORMALIZATION_FAILED", "normalization", err.Error())
	}
	report := validator.Validate(ctx, canonical)
	if store, ok := canonicalStore.(CanonicalEventStore); ok {
		validationErrors := []byte("[]")
		if !report.Valid() {
			validationErrors, err = json.Marshal(report.Issues)
			if err != nil {
				return contracts.EconomicEvent{}, identity.TenantContext{}, "", false, err
			}
		}
		if err := store.SaveCanonicalEvent(ctx, canonical, report.Valid(), validationErrors); err != nil {
			return contracts.EconomicEvent{}, identity.TenantContext{}, "", false, err
		}
	}
	if ctx.Err() != nil {
		return contracts.EconomicEvent{}, identity.TenantContext{}, "", false, ctx.Err()
	}
	if !report.Valid() {
		code := "VALIDATION_FAILED"
		if len(report.Issues) > 0 && report.Issues[0].Code != "" {
			code = report.Issues[0].Code
		}
		return contracts.EconomicEvent{}, identity.TenantContext{}, "", true, fail(ctx, item, code, "validation", report.Detail)
	}
	companyID, err := uuid.Parse(item.Envelope.CompanyID)
	if err != nil {
		return contracts.EconomicEvent{}, identity.TenantContext{}, "", true, fail(ctx, item, "INVALID_COMPANY_ID", "identity", "company_id is not a valid UUID")
	}
	tenant, err := identityResolver.Resolve(ctx, item.Envelope.SourceSystem, item.Envelope.TenantID, companyID, item.Envelope.LedgerID)
	if err != nil {
		if !errors.Is(err, identity.ErrUnauthorizedSourceBinding) {
			return contracts.EconomicEvent{}, identity.TenantContext{}, "", false, err
		}
		return contracts.EconomicEvent{}, identity.TenantContext{}, "", true, fail(ctx, item, "UNAUTHORIZED_SOURCE_BINDING", "identity", "source binding is not authorized")
	}
	route, err := selector.Select(ctx, canonical)
	if err != nil {
		return contracts.EconomicEvent{}, identity.TenantContext{}, "", true, fail(ctx, item, "UNSUPPORTED_PROCESSING_ROUTE", "routing", err.Error())
	}
	return canonical, tenant, route, false, nil
}
