package rules

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
)

func (s *Service) releaseFor(ctx context.Context, event contracts.DerivedFinancialEvent, rule Rule) (KnowledgeRelease, error) {
	releaseID := rule.KnowledgeReleaseID
	if releaseID == uuid.Nil {
		if strings.TrimSpace(event.KnowledgeReleaseID) == "" {
			return KnowledgeRelease{}, fmt.Errorf("%w: neither rule nor event pins a knowledge release", ErrInvalidKnowledgeRelease)
		}
		parsed, err := uuid.Parse(strings.TrimSpace(event.KnowledgeReleaseID))
		if err != nil {
			return KnowledgeRelease{}, fmt.Errorf("%w: event knowledge release: %v", ErrInvalidKnowledgeRelease, err)
		}
		releaseID = parsed
	}
	release, err := s.store.KnowledgeRelease(ctx, releaseID)
	if err != nil {
		return KnowledgeRelease{}, err
	}
	if err := release.Validate(); err != nil {
		return KnowledgeRelease{}, fmt.Errorf("%w: %v", ErrInvalidKnowledgeRelease, err)
	}
	if release.ID != releaseID {
		return KnowledgeRelease{}, fmt.Errorf("%w: returned release %s does not match requested %s", ErrInvalidKnowledgeRelease, release.ID, releaseID)
	}
	if strings.TrimSpace(event.KnowledgeReleaseID) != "" && strings.TrimSpace(event.KnowledgeReleaseID) != release.ID.String() {
		return KnowledgeRelease{}, fmt.Errorf("%w: event pins release %s but rule selects %s", ErrInvalidKnowledgeRelease, event.KnowledgeReleaseID, release.ID)
	}
	companyID, err := uuid.Parse(strings.TrimSpace(event.CompanyID))
	if err != nil {
		return KnowledgeRelease{}, fmt.Errorf("%w: company_id: %v", ErrInvalidKnowledgeRelease, err)
	}
	if !release.AppliesTo(Scope{TenantID: event.TenantID, CompanyID: companyID}) {
		return KnowledgeRelease{}, fmt.Errorf("%w: release %s scope does not apply to the event", ErrInvalidKnowledgeRelease, release.ID)
	}
	if release.EffectiveFrom.After(event.EffectiveAt) ||
		(release.EffectiveTo != nil && !event.EffectiveAt.Before(*release.EffectiveTo)) {
		return KnowledgeRelease{}, fmt.Errorf("%w: release %s is not effective at %s", ErrInvalidKnowledgeRelease, release.ID, event.EffectiveAt.UTC().Format(time.RFC3339Nano))
	}
	return release, nil
}

func (s *Service) noImpactDecision(event contracts.DerivedFinancialEvent, rule Rule, release KnowledgeRelease) (contracts.DerivationDecision, error) {
	decidedAt := time.Now().UTC()
	if s.now != nil {
		decidedAt = s.now().UTC()
	}
	decision := contracts.DerivationDecision{
		ID:                     decisionID(event.ParentEventID, "", rule.RuleID, rule.Version, release.ID.String(), string(contracts.DerivationOutcomeNoImpact)),
		ParentEventID:          event.ParentEventID,
		ParentIdempotencyKey:   event.ParentIdempotencyKey,
		SubIdempotencyKey:      "",
		Outcome:                contracts.DerivationOutcomeNoImpact,
		DerivedCount:           0,
		RuleID:                 rule.RuleID,
		RuleVersion:            rule.Version,
		ReasonCode:             rule.ReasonCode,
		KnowledgeReleaseID:     release.ID.String(),
		EventDictionaryVersion: release.EventDictionaryVersion,
		DataDictionaryVersion:  release.DataDictionaryVersion,
		ContractSchemaVersion:  release.ContractSchemaVersion,
		DecidedAt:              decidedAt,
	}
	if err := decision.Validate(); err != nil {
		return contracts.DerivationDecision{}, fmt.Errorf("%w: %v", ErrInvalidDecision, err)
	}
	return decision, nil
}

// decisionID derives a stable identifier from the decision's evidence so replay
// cannot create a second row for the same parent and semantic sub-key.
func decisionID(parentEventID, subKey, ruleID, ruleVersion, releaseID, outcome string) string {
	payload := strings.Join([]string{
		"ufis-derivation-decision-v1",
		parentEventID,
		subKey,
		ruleID,
		ruleVersion,
		releaseID,
		outcome,
	}, "\x00")
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(payload)).String()
}
