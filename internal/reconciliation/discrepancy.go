package reconciliation

import (
	"github.com/google/uuid"
)

func ufisDiscrepancy(ref string, source SourceRecord, parent IntegrationRecord, class DiscrepancyType, child DerivedRecord) Discrepancy {
	d := discrepancyFor(ref, source, IntegrationRecord{
		EventID: parent.EventID, SourceRef: parent.SourceRef, Status: parent.Status,
		Amount: child.Amount, Currency: child.Currency, EngineStatus: child.PostingStatus,
		EngineEntryID: child.EngineEntryID, EngineValue: child.EngineAmount,
	}, class)
	d.KnowledgeReleaseID = child.KnowledgeReleaseID
	d.RuleVersion = child.RuleVersion
	d.MappingVersion = child.MappingVersion
	if child.DerivedEventID == "" {
		for _, row := range parent.DerivedEvents {
			if d.KnowledgeReleaseID == "" {
				d.KnowledgeReleaseID = row.KnowledgeReleaseID
			}
			if d.RuleVersion == "" {
				d.RuleVersion = row.RuleVersion
			}
			if d.MappingVersion == "" {
				d.MappingVersion = row.MappingVersion
			}
		}
	}
	if d.KnowledgeReleaseID == "" {
		d.KnowledgeReleaseID = parent.KnowledgeReleaseID
	}
	if d.RuleVersion == "" {
		d.RuleVersion = parent.DerivationRuleVersion
	}
	d.ExpectedChildCount = parent.ExpectedChildCount
	if d.ExpectedChildCount == 0 {
		d.ExpectedChildCount = len(parent.DerivedEvents)
	}
	d.PostedChildCount = 0
	for _, row := range parent.DerivedEvents {
		if confirmedPosted(row) {
			d.PostedChildCount++
		}
	}
	d.PostingPolicy = parent.PostingPolicy
	d.PostingSetStatus = parent.PostingSetStatus
	return d
}

func confirmedPosted(child DerivedRecord) bool {
	return child.Status == "POSTED" && child.PostingStatus == "POSTED" && child.EngineEntryID != ""
}

func firstIntegration(rows []IntegrationRecord) IntegrationRecord {
	if len(rows) == 0 {
		return IntegrationRecord{}
	}
	return rows[0]
}

func discrepancyFor(ref string, source SourceRecord, integration IntegrationRecord, class DiscrepancyType) Discrepancy {
	d := Discrepancy{ID: uuid.New(), EventID: integration.EventID, SourceRef: ref,
		Type: class, Currency: source.Currency, IntegrationStatus: integration.Status,
		EngineEntryID: integration.EngineEntryID}
	if source.Currency == "" {
		d.Currency = integration.Currency
	}
	if source.SourceRef != "" {
		expected := source.Amount
		d.ExpectedAmount = &expected
	}
	if integration.SourceRef != "" {
		actual := integration.Amount
		d.IntegrationAmount = &actual
		engine := integration.EngineValue
		d.EngineAmount = &engine
	}
	return d
}

func isRejected(status string) bool {
	switch status {
	case "REJECTED", "TERMINAL_FAILED", "ENGINE_REJECTED":
		return true
	default:
		return false
	}
}
