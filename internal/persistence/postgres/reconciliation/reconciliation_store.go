package reconciliation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/reconciliation"
	"github.com/shopspring/decimal"
)

func nullableText(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

type ReconciliationStore struct{ pool *pgxpool.Pool }

func NewReconciliationStore(pool *pgxpool.Pool) (*ReconciliationStore, error) {
	if pool == nil {
		return nil, errors.New("postgres reconciliation: pool is required")
	}
	return &ReconciliationStore{pool: pool}, nil
}

func (s *ReconciliationStore) LoadIntegrationRecords(ctx context.Context, request reconciliation.RunRequest) ([]reconciliation.IntegrationRecord, error) {
	if s == nil || s.pool == nil {
		return nil, errors.New("postgres reconciliation: store is not configured")
	}
	sourceRefs := make([]string, 0, len(request.Source))
	seenRefs := make(map[string]struct{}, len(request.Source))
	for _, source := range request.Source {
		if _, exists := seenRefs[source.SourceRef]; !exists {
			sourceRefs = append(sourceRefs, source.SourceRef)
			seenRefs[source.SourceRef] = struct{}{}
		}
	}
	rows, err := s.pool.Query(ctx, `
		SELECT q.event_id, q.source_event_id, q.status,
		       COALESCE(norm.amount, '0'), COALESCE(norm.currency, ''),
		       COALESCE(engine.status, ''), COALESCE(engine.entry_id, ''),
		       COALESCE(engine.amount, '0'), COALESCE(engine.currency, ''),
		       COALESCE(entries.entry_count, 0), q.occurred_at,
		       COALESCE(decision.outcome, ''), COALESCE(decision.rule_id, ''),
		       COALESCE(decision.rule_version, ''), COALESCE(decision.reason_code, ''),
		       COALESCE(decision.knowledge_release_id::text, ''),
		       COALESCE(decision.derived_count, children.child_count, 0),
		       COALESCE(posting.policy, ''), COALESCE(posting.status, ''),
		       (decision.outcome IS NOT NULL OR children.child_count > 0 OR q.status IN ('NO_FINANCIAL_IMPACT','PARTIALLY_POSTED'))
		FROM inbox_events q
		LEFT JOIN LATERAL (
			SELECT n.canonical_event #>> '{totals,total,amount}' AS amount,
			       n.canonical_event #>> '{currency}' AS currency
			FROM normalization_records n WHERE n.event_id=q.event_id
			ORDER BY n.created_at DESC LIMIT 1
		) norm ON TRUE
		LEFT JOIN LATERAL (
			SELECT e.status, e.engine_entry_id::text AS entry_id,
			       e.amount::text AS amount, e.currency
			FROM engine_submissions e WHERE e.event_id=q.event_id
			ORDER BY e.updated_at DESC, e.submitted_at DESC LIMIT 1
		) engine ON TRUE
		LEFT JOIN LATERAL (
			SELECT count(DISTINCT e.engine_entry_id)::int AS entry_count
			FROM engine_submissions e WHERE e.event_id=q.event_id
			  AND e.status='POSTED' AND e.engine_entry_id IS NOT NULL
		) entries ON TRUE
		LEFT JOIN LATERAL (
			SELECT d.outcome,d.rule_id,d.rule_version,d.reason_code,d.knowledge_release_id,d.derived_count
			FROM derivation_decisions d WHERE d.parent_event_id=q.event_id
			ORDER BY (d.outcome='NO_FINANCIAL_IMPACT') DESC,(d.sub_idempotency_key='') DESC,d.created_at DESC
			LIMIT 1
		) decision ON TRUE
		LEFT JOIN LATERAL (
			SELECT count(*)::int AS child_count FROM derived_financial_events e
			WHERE e.parent_event_id=q.event_id
		) children ON TRUE
		LEFT JOIN LATERAL (
			SELECT p.policy,p.status FROM posting_sets p WHERE p.parent_event_id=q.event_id
			ORDER BY p.updated_at DESC,p.created_at DESC LIMIT 1
		) posting ON TRUE
		WHERE q.tenant_id=$1 AND q.company_id=$2 AND q.source_system=$3
		  AND q.ledger_id=$4
		  AND q.effective_at >= $5 AND q.effective_at < $6
		  AND (COALESCE(norm.currency, engine.currency, '')=$7 OR q.source_event_id=ANY($8::text[]))
		ORDER BY q.source_event_id, q.received_at, q.event_id`,
		request.TenantID, request.CompanyID, request.SourceSystem, request.LedgerID,
		request.PeriodStart, request.PeriodEnd, request.Currency, sourceRefs)
	if err != nil {
		return nil, fmt.Errorf("postgres reconciliation: query integration records: %w", err)
	}
	defer rows.Close()
	var records []reconciliation.IntegrationRecord
	recordsByID := make(map[string]int)
	for rows.Next() {
		var row reconciliation.IntegrationRecord
		var status, amount, currency, engineStatus, engineEntryID, engineAmount, engineCurrency string
		if err := rows.Scan(&row.EventID, &row.SourceRef, &status, &amount, &currency,
			&engineStatus, &engineEntryID, &engineAmount, &engineCurrency,
			&row.EngineEntryCount, &row.OccurredAt, &row.DerivationOutcome, &row.DerivationRuleID,
			&row.DerivationRuleVersion, &row.DerivationReasonCode, &row.KnowledgeReleaseID,
			&row.ExpectedChildCount, &row.PostingPolicy, &row.PostingSetStatus, &row.HasUFISEvidence); err != nil {
			return nil, fmt.Errorf("postgres reconciliation: scan integration record: %w", err)
		}
		row.Status, row.Currency, row.EngineStatus = status, currency, engineStatus
		row.EngineEntryID, row.EngineCurrency = engineEntryID, engineCurrency
		if row.Amount, err = decimal.NewFromString(amount); err != nil {
			return nil, fmt.Errorf("postgres reconciliation: decode integration amount: %w", err)
		}
		if row.EngineValue, err = decimal.NewFromString(engineAmount); err != nil {
			return nil, fmt.Errorf("postgres reconciliation: decode engine amount: %w", err)
		}
		recordsByID[row.EventID] = len(records)
		records = append(records, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres reconciliation: read integration records: %w", err)
	}
	if len(records) == 0 {
		return records, nil
	}
	parentIDs := make([]string, 0, len(records))
	for _, row := range records {
		if row.HasUFISEvidence {
			parentIDs = append(parentIDs, row.EventID)
		}
	}
	if len(parentIDs) == 0 {
		return records, nil
	}
	childRows, err := s.pool.Query(ctx, `
		SELECT child.parent_event_id, child.derived_event_id::text, child.sub_idempotency_key,
		       child.amount::text, child.currency, child.derived_status, child.rule_id,
		       COALESCE(NULLIF(member.rule_version,''),child.rule_version),
		       COALESCE(NULLIF(member.mapping_version,''),child.mapping_version), child.knowledge_release_id::text,
		       COALESCE(member.status, submission.status, ''),
		       COALESCE(NULLIF(member.engine_entry_id,''), submission.entry_id, ''),
		       COALESCE(submission.amount, '0'), COALESCE(submission.currency, ''),
		       (submission.amount IS NOT NULL), COALESCE(submission.submission_count,0),
		       COALESCE(member.command_payload::text,'{}'), COALESCE(posting.policy,''), COALESCE(posting.status,'')
		FROM derived_financial_events child
		LEFT JOIN LATERAL (
			SELECT m.status,m.engine_entry_id,m.command_payload,m.rule_version,m.mapping_version
			FROM posting_set_members m
			WHERE m.derived_event_id=child.derived_event_id AND m.command_key=child.sub_idempotency_key
			ORDER BY m.updated_at DESC LIMIT 1
		) member ON TRUE
		LEFT JOIN LATERAL (
			SELECT e.status,e.engine_entry_id::text AS entry_id,e.amount::text AS amount,e.currency,
			       (SELECT count(DISTINCT submitted.engine_entry_id)::int
			        FROM engine_submissions submitted
			        WHERE submitted.event_id=child.parent_event_id
			          AND submitted.idempotency_key=child.sub_idempotency_key
			          AND submitted.status='POSTED' AND submitted.engine_entry_id IS NOT NULL) AS submission_count
			FROM engine_submissions e
			WHERE e.event_id=child.parent_event_id AND e.idempotency_key=child.sub_idempotency_key
			ORDER BY e.updated_at DESC,e.submitted_at DESC LIMIT 1
		) submission ON TRUE
		LEFT JOIN LATERAL (
			SELECT p.policy,p.status FROM posting_sets p WHERE p.id=child.posting_set_id
		) posting ON TRUE
		WHERE child.parent_event_id=ANY($1::text[])
		ORDER BY child.parent_event_id,child.sub_idempotency_key`, parentIDs)
	if err != nil {
		return nil, fmt.Errorf("postgres reconciliation: query derived events: %w", err)
	}
	defer childRows.Close()
	for childRows.Next() {
		var parentID, childID, subKey, childAmount, childCurrency, childStatus string
		var ruleID, ruleVersion, mappingVersion, releaseID string
		var postingStatus, entryID, engineAmount, engineCurrency, payload, postingPolicy, postingSetStatus string
		var engineAmountPresent bool
		var submissionCount int
		if err := childRows.Scan(&parentID, &childID, &subKey, &childAmount, &childCurrency, &childStatus,
			&ruleID, &ruleVersion, &mappingVersion, &releaseID, &postingStatus, &entryID,
			&engineAmount, &engineCurrency, &engineAmountPresent, &submissionCount, &payload,
			&postingPolicy, &postingSetStatus); err != nil {
			return nil, fmt.Errorf("postgres reconciliation: scan derived event: %w", err)
		}
		parentIndex, ok := recordsByID[parentID]
		if !ok {
			continue
		}
		child := reconciliation.DerivedRecord{
			DerivedEventID: childID, SubIdempotencyKey: subKey, Currency: childCurrency,
			Status: childStatus, PostingStatus: postingStatus, EngineEntryID: entryID,
			EngineCurrency: engineCurrency, EngineAmountPresent: engineAmountPresent,
			EngineSubmissionCount: submissionCount, RuleID: ruleID, RuleVersion: ruleVersion,
			MappingVersion: mappingVersion, KnowledgeReleaseID: releaseID,
			PostingPolicy: postingPolicy, PostingSetStatus: postingSetStatus,
		}
		if child.Amount, err = decimal.NewFromString(childAmount); err != nil {
			return nil, fmt.Errorf("postgres reconciliation: decode derived amount: %w", err)
		}
		if child.EngineAmount, err = decimal.NewFromString(engineAmount); err != nil {
			return nil, fmt.Errorf("postgres reconciliation: decode submitted amount: %w", err)
		}
		if err := json.Unmarshal([]byte(payload), &struct {
			Lines *[]reconciliation.PostingLine `json:"Lines"`
		}{Lines: &child.PostingLines}); err != nil {
			return nil, fmt.Errorf("postgres reconciliation: decode posting command: %w", err)
		}
		records[parentIndex].DerivedEvents = append(records[parentIndex].DerivedEvents, child)
	}
	if err := childRows.Err(); err != nil {
		return nil, fmt.Errorf("postgres reconciliation: read derived events: %w", err)
	}
	return records, nil
}

func (s *ReconciliationStore) SaveRun(ctx context.Context, run reconciliation.Run) error {
	if s == nil || s.pool == nil || run.ID == uuid.Nil {
		return errors.New("postgres reconciliation: store and run ID are required")
	}
	sourceSummary, err := json.Marshal(run.Request.Source)
	if err != nil {
		return fmt.Errorf("postgres reconciliation: encode source summary: %w", err)
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("postgres reconciliation: begin run: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `
		INSERT INTO reconciliation_runs (
			id, tenant_id, company_id, source_system, ledger_id, period_start,
			period_end, currency, status, source_count, integration_count,
			posted_count, source_amount, integration_amount, engine_amount,
			source_summary, created_at, completed_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'COMPLETED',$9,$10,$11,$12,$13,$14,$15::jsonb,NOW(),NOW())`,
		run.ID, run.Request.TenantID, run.Request.CompanyID, run.Request.SourceSystem,
		run.Request.LedgerID, run.Request.PeriodStart, run.Request.PeriodEnd,
		run.Request.Currency, run.SourceCount, run.IntegrationCount, run.PostedCount,
		run.SourceAmount, run.IntegrationAmount, run.EngineAmount, string(sourceSummary))
	if err != nil {
		return fmt.Errorf("postgres reconciliation: insert run: %w", err)
	}
	for _, item := range run.Discrepancies {
		var expected, actual, engine any
		if item.ExpectedAmount != nil {
			expected = item.ExpectedAmount.String()
		}
		if item.IntegrationAmount != nil {
			actual = item.IntegrationAmount.String()
		}
		if item.EngineAmount != nil {
			engine = item.EngineAmount.String()
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO reconciliation_items (
				id, run_id, event_id, source_ref, discrepancy_type,
				expected_amount, actual_amount, engine_amount, currency,
				integration_status, engine_entry_id, status, knowledge_release_id,
				rule_version, mapping_version, expected_child_count, posted_child_count,
				posting_policy, posting_set_status, posting_disposition
			) VALUES ($1,$2,NULLIF($3,''),$4,$5,$6,$7,$8,$9,$10,NULLIF($11,''),'OPEN',
				NULLIF($12,'')::uuid,$13,$14,NULLIF($15,0),$16,$17,$18,$19)`,
			item.ID, run.ID, item.EventID, item.SourceRef, string(item.Type), expected,
			actual, engine, nullableText(item.Currency), item.IntegrationStatus, item.EngineEntryID,
			item.KnowledgeReleaseID, item.RuleVersion, item.MappingVersion, item.ExpectedChildCount,
			item.PostedChildCount, item.PostingPolicy, item.PostingSetStatus, item.PostingDisposition)
		if err != nil {
			return fmt.Errorf("postgres reconciliation: insert discrepancy: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("postgres reconciliation: commit run: %w", err)
	}
	return nil
}

func (s *ReconciliationStore) ResolveDiscrepancy(ctx context.Context, tenantID string, companyID, itemID uuid.UUID, actor, reason, evidence string) error {
	if s == nil || s.pool == nil || tenantID == "" || companyID == uuid.Nil || itemID == uuid.Nil || actor == "" || reason == "" || evidence == "" {
		return reconciliation.ErrInvalidResolution
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE reconciliation_items i
		SET status='RESOLVED', resolved_by=$4, resolution_note=$5,
		    evidence_reference=$6, resolved_at=NOW()
		FROM reconciliation_runs r
		WHERE i.id=$1 AND i.run_id=r.id AND r.tenant_id=$2 AND r.company_id=$3
		  AND i.status='OPEN'`, itemID, tenantID, companyID, actor, reason, evidence)
	if err != nil {
		return fmt.Errorf("postgres reconciliation: resolve discrepancy: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return reconciliation.ErrDiscrepancyNotFound
	}
	return nil
}
