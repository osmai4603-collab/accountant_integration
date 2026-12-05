package reconciliation

import (
	"time"

	"github.com/google/uuid"
)

func Reconcile(request RunRequest, integration []IntegrationRecord, now time.Time) Run {
	runID := request.RunID
	if runID == uuid.Nil {
		runID = uuid.New()
	}
	run := Run{ID: runID, Request: request, SourceCount: len(request.Source), IntegrationCount: len(integration), CreatedAt: now}
	sourceByRef := make(map[string][]SourceRecord, len(request.Source))
	integrationByRef := make(map[string][]IntegrationRecord, len(integration))
	for _, row := range request.Source {
		sourceByRef[row.SourceRef] = append(sourceByRef[row.SourceRef], row)
		run.SourceAmount = run.SourceAmount.Add(row.Amount)
	}
	for _, row := range integration {
		integrationByRef[row.SourceRef] = append(integrationByRef[row.SourceRef], row)
		if row.HasUFISEvidence {
			for _, child := range row.DerivedEvents {
				if child.Currency == request.Currency {
					run.IntegrationAmount = run.IntegrationAmount.Add(child.Amount)
				}
				if confirmedPosted(child) {
					run.PostedCount++
					engineAmount := child.EngineAmount
					if !child.EngineAmountPresent {
						engineAmount = child.Amount
					}
					run.EngineAmount = run.EngineAmount.Add(engineAmount)
				}
			}
		} else if row.Currency == request.Currency {
			run.IntegrationAmount = run.IntegrationAmount.Add(row.Amount)
		}
		if !row.HasUFISEvidence && row.EngineStatus == "POSTED" && row.EngineEntryID != "" {
			run.PostedCount++
			run.EngineAmount = run.EngineAmount.Add(row.EngineValue)
		}
	}

	for sourceRef, sources := range sourceByRef {
		integrations := integrationByRef[sourceRef]
		if len(sources) > 1 || len(integrations) > 1 {
			run.Discrepancies = append(run.Discrepancies, discrepancyFor(sourceRef, sources[0], firstIntegration(integrations), DiscrepancyDuplicate))
			continue
		}
		if len(integrations) == 0 {
			run.Discrepancies = append(run.Discrepancies, discrepancyFor(sourceRef, sources[0], IntegrationRecord{}, DiscrepancyMissing))
			continue
		}
		row := integrations[0]
		if row.HasUFISEvidence {
			run.Discrepancies = append(run.Discrepancies, reconcileUFIS(sourceRef, sources[0], row)...)
			continue
		}
		if row.EngineEntryCount > 1 {
			run.Discrepancies = append(run.Discrepancies, discrepancyFor(sourceRef, sources[0], row, DiscrepancyDuplicate))
			continue
		}
		if isRejected(row.Status) || isRejected(row.EngineStatus) {
			run.Discrepancies = append(run.Discrepancies, discrepancyFor(sourceRef, sources[0], row, DiscrepancyRejected))
			continue
		}
		if row.Status != "POSTED" || row.EngineStatus != "POSTED" || row.EngineEntryID == "" {
			run.Discrepancies = append(run.Discrepancies, discrepancyFor(sourceRef, sources[0], row, DiscrepancyDelayed))
			continue
		}
		if row.Currency != sources[0].Currency || row.EngineCurrency != sources[0].Currency ||
			!row.Amount.Equal(sources[0].Amount) || !row.EngineValue.Equal(sources[0].Amount) {
			run.Discrepancies = append(run.Discrepancies, discrepancyFor(sourceRef, sources[0], row, DiscrepancyValueMismatch))
		}
	}
	for sourceRef, integrations := range integrationByRef {
		if _, exists := sourceByRef[sourceRef]; !exists {
			run.Discrepancies = append(run.Discrepancies, discrepancyFor(sourceRef, SourceRecord{}, firstIntegration(integrations), DiscrepancyMissing))
		}
	}
	return run
}

func reconcileUFIS(ref string, source SourceRecord, parent IntegrationRecord) []Discrepancy {
	if parent.Status == "NO_FINANCIAL_IMPACT" {
		if parent.DerivationOutcome == "NO_FINANCIAL_IMPACT" &&
			parent.DerivationRuleID != "" && parent.DerivationRuleVersion != "" &&
			parent.DerivationReasonCode != "" && parent.KnowledgeReleaseID != "" &&
			parent.ExpectedChildCount == 0 && len(parent.DerivedEvents) == 0 {
			return nil
		}
		return []Discrepancy{ufisDiscrepancy(ref, source, parent, DiscrepancyUnsubstantiatedNoImpact, DerivedRecord{})}
	}
	if parent.DerivationOutcome == "NO_FINANCIAL_IMPACT" {
		if parent.Status == "PROCESSING" || parent.Status == "QUEUED" || parent.Status == "ACCEPTED" || parent.Status == "SUBMITTED" {
			return []Discrepancy{ufisDiscrepancy(ref, source, parent, DiscrepancyPending, DerivedRecord{})}
		}
		return []Discrepancy{ufisDiscrepancy(ref, source, parent, DiscrepancyValueMismatch, DerivedRecord{})}
	}

	expected := parent.ExpectedChildCount
	if expected == 0 {
		expected = len(parent.DerivedEvents)
	}
	if len(parent.DerivedEvents) == 0 {
		switch parent.Status {
		case "DEFERRED":
			return []Discrepancy{ufisDiscrepancy(ref, source, parent, DiscrepancyDeferred, DerivedRecord{})}
		case "PENDING", "PROCESSING", "QUEUED", "ACCEPTED", "SUBMITTED":
			return []Discrepancy{ufisDiscrepancy(ref, source, parent, DiscrepancyPending, DerivedRecord{})}
		}
	}
	if expected == 0 {
		return []Discrepancy{ufisDiscrepancy(ref, source, parent, DiscrepancyMissing, DerivedRecord{})}
	}

	seen := make(map[string]struct{}, len(parent.DerivedEvents))
	posted := 0
	var findings []Discrepancy
	for _, child := range parent.DerivedEvents {
		if child.SubIdempotencyKey == "" {
			findings = append(findings, ufisDiscrepancy(ref, source, parent, DiscrepancyValueMismatch, child))
			continue
		}
		if _, exists := seen[child.SubIdempotencyKey]; exists || child.EngineSubmissionCount > 1 {
			findings = append(findings, ufisDiscrepancy(ref, source, parent, DiscrepancyDuplicate, child))
			continue
		}
		seen[child.SubIdempotencyKey] = struct{}{}
		if child.PostingStatus == "POSTED" && child.EngineEntryID != "" && child.Status != "POSTED" {
			findings = append(findings, ufisDiscrepancy(ref, source, parent, DiscrepancyValueMismatch, child))
			continue
		}
		if confirmedPosted(child) {
			posted++
			if !postedChildMatches(child) {
				findings = append(findings, ufisDiscrepancy(ref, source, parent, DiscrepancyValueMismatch, child))
			}
			continue
		}
	}
	if len(parent.DerivedEvents) > expected {
		findings = append(findings, ufisDiscrepancy(ref, source, parent, DiscrepancyDuplicate, DerivedRecord{}))
		return findings
	}
	if posted > 0 && (posted < expected || len(parent.DerivedEvents) < expected) {
		item := ufisDiscrepancy(ref, source, parent, DiscrepancyPartialNEventMismatch, DerivedRecord{})
		item.PostedChildCount = posted
		switch {
		case parent.PostingPolicy == "INDEPENDENT" && parent.Status == "PARTIALLY_POSTED" && parent.PostingSetStatus == "PARTIALLY_POSTED":
			item.PostingDisposition = "EXPECTED_PARTIAL"
		case parent.PostingPolicy == "ATOMIC":
			item.PostingDisposition = "ATOMIC_POLICY_VIOLATION"
		default:
			item.PostingDisposition = "PARENT_STATE_OR_POLICY_MISMATCH"
		}
		findings = append(findings, item)
		return findings
	}
	if len(parent.DerivedEvents) < expected {
		findings = append(findings, ufisDiscrepancy(ref, source, parent, DiscrepancyMissing, DerivedRecord{}))
		for _, child := range parent.DerivedEvents {
			if child.PostingStatus == "DEFERRED" || child.Status == "DEFERRED" {
				findings = append(findings, ufisDiscrepancy(ref, source, parent, DiscrepancyDeferred, child))
			} else if child.Status == "FAILED" || child.Status == "REVERSED" || child.PostingStatus == "FAILED" {
				findings = append(findings, ufisDiscrepancy(ref, source, parent, DiscrepancyRejected, child))
			} else if !confirmedPosted(child) {
				findings = append(findings, ufisDiscrepancy(ref, source, parent, DiscrepancyPending, child))
			}
		}
		return findings
	}
	if posted == expected {
		return findings
	}
	for _, child := range parent.DerivedEvents {
		if child.PostingStatus == "POSTED" && child.EngineEntryID != "" && child.Status != "POSTED" {
			continue
		}
		if child.PostingStatus == "DEFERRED" || child.Status == "DEFERRED" {
			findings = append(findings, ufisDiscrepancy(ref, source, parent, DiscrepancyDeferred, child))
		} else if child.Status == "FAILED" || child.Status == "REVERSED" || child.PostingStatus == "FAILED" {
			findings = append(findings, ufisDiscrepancy(ref, source, parent, DiscrepancyRejected, child))
		} else {
			findings = append(findings, ufisDiscrepancy(ref, source, parent, DiscrepancyPending, child))
		}
	}
	return findings
}
