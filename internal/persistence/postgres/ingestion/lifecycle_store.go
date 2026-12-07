package ingestion

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
	"github.com/osmai4603-collab/accountant_integration/internal/orchestration"
)

type LifecycleStore struct{ pool *pgxpool.Pool }

func NewLifecycleStore(pool *pgxpool.Pool) (*LifecycleStore, error) {
	if pool == nil {
		return nil, errors.New("postgres lifecycle: pool is required")
	}
	return &LifecycleStore{pool: pool}, nil
}

func (s *LifecycleStore) ClaimNext(ctx context.Context, workerID string, lease time.Duration, policy orchestration.ClaimPolicy) (orchestration.WorkItem, bool, error) {
	if s == nil || s.pool == nil || workerID == "" || lease <= 0 {
		return orchestration.WorkItem{}, false, errors.New("postgres lifecycle: store, worker ID, and positive lease are required")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return orchestration.WorkItem{}, false, fmt.Errorf("postgres lifecycle: begin claim: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var item orchestration.WorkItem
	var rawEnvelope []byte
	var status string
	allowUFIS := policy.AllowUFISResumeWhenPostedSetExists
	err = tx.QueryRow(ctx, `
		SELECT q.event_id, q.raw_payload_bytes, q.envelope, q.payload_digest,
		       COALESCE(q.ordering_key, ''), q.status, q.version, q.fencing_token, q.attempt_count, q.retry_attempt
		FROM inbox_events AS q
		WHERE (
			q.status IN ('ACCEPTED', 'QUEUED')
			OR (q.status='RETRY_WAIT' AND q.next_retry_at <= NOW())
			OR (q.status IN ('PROCESSING', 'SUBMITTED') AND q.lease_until <= NOW())
			OR ($1::boolean AND q.status IN ('PARTIALLY_POSTED', 'RECONCILIATION_REQUIRED')
			    AND EXISTS (SELECT 1 FROM posting_sets ps WHERE ps.parent_event_id=q.event_id)
			    AND (q.lease_until IS NULL OR q.lease_until <= NOW()))
		)
		AND (
			q.ordering_key IS NULL OR NOT EXISTS (
				SELECT 1 FROM inbox_events AS prior
				WHERE prior.ordering_key=q.ordering_key
				  AND (prior.received_at, prior.event_id) < (q.received_at, q.event_id)
				  AND prior.convoy_bypassed_at IS NULL
				  AND prior.status NOT IN ('POSTED', 'REJECTED', 'NO_FINANCIAL_IMPACT')
			)
		)
		ORDER BY q.received_at ASC, q.event_id ASC
		LIMIT 1
		FOR UPDATE OF q SKIP LOCKED`, allowUFIS).Scan(
		&item.Envelope.EventID, &item.RawPayload, &rawEnvelope, &item.PayloadDigest,
		&item.OrderingKey, &status, &item.Version, &item.FencingToken, &item.AttemptCount, &item.RetryAttempt)
	if errors.Is(err, pgx.ErrNoRows) {
		return orchestration.WorkItem{}, false, nil
	}
	if err != nil {
		return orchestration.WorkItem{}, false, fmt.Errorf("postgres lifecycle: select next event: %w", err)
	}
	if err := json.Unmarshal(rawEnvelope, &item.Envelope); err != nil {
		return orchestration.WorkItem{}, false, fmt.Errorf("postgres lifecycle: decode event envelope: %w", err)
	}
	item.Status = contracts.EventStatus(status)
	if item.Status == contracts.StatusAccepted {
		tag, err := tx.Exec(ctx, `UPDATE inbox_events SET status='QUEUED', version=version+1, updated_at=NOW() WHERE event_id=$1 AND status='ACCEPTED' AND version=$2`, item.Envelope.EventID, item.Version)
		if err != nil {
			return orchestration.WorkItem{}, false, fmt.Errorf("postgres lifecycle: queue accepted event: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return orchestration.WorkItem{}, false, orchestration.ErrStaleLease
		}
		item.Version++
		item.Status = contracts.StatusQueued
	}
	var claimedStatus string
	err = tx.QueryRow(ctx, `
		UPDATE inbox_events
		SET status=CASE WHEN status IN ('QUEUED','RETRY_WAIT') THEN 'PROCESSING' ELSE status END,
		    lease_owner=$2, lease_until=NOW()+($3 * INTERVAL '1 millisecond'),
		    fencing_token=fencing_token+1, version=version+1,
	    attempt_count=attempt_count+1,
	    retry_attempt=CASE WHEN status='RETRY_WAIT' THEN retry_attempt+1 WHEN status='QUEUED' THEN 0 ELSE retry_attempt END,
	    updated_at=NOW()
		WHERE event_id=$1 AND version=$4
		RETURNING status, version, fencing_token, attempt_count, retry_attempt`,
		item.Envelope.EventID, workerID, lease.Milliseconds(), item.Version).
		Scan(&claimedStatus, &item.Version, &item.FencingToken, &item.AttemptCount, &item.RetryAttempt)
	if err != nil {
		return orchestration.WorkItem{}, false, fmt.Errorf("postgres lifecycle: claim event: %w", err)
	}
	item.Status = contracts.EventStatus(claimedStatus)
	if err := tx.Commit(ctx); err != nil {
		return orchestration.WorkItem{}, false, fmt.Errorf("postgres lifecycle: commit claim: %w", err)
	}
	return item, true, nil
}

func (s *LifecycleStore) Transition(ctx context.Context, transition orchestration.EventTransition) (int64, error) {
	if s == nil || s.pool == nil {
		return 0, errors.New("postgres lifecycle: store is not configured")
	}
	if transition.EventID == "" || transition.ExpectedVersion < 1 || transition.FencingToken < 1 {
		return 0, errors.New("postgres lifecycle: event ID, positive version, and fencing token are required")
	}
	if err := contracts.ValidateTransition(transition.From, transition.To); err != nil {
		return 0, err
	}
	if transition.To == contracts.StatusRetryWait && transition.NextRetryAt.IsZero() {
		return 0, errors.New("postgres lifecycle: retry-wait transition requires next_retry_at")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, fmt.Errorf("postgres lifecycle: begin transition: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var version int64
	err = tx.QueryRow(ctx, `
		UPDATE inbox_events
		SET status=$2, version=version+1, updated_at=NOW(),
		    lease_owner=CASE WHEN $2='SUBMITTED' THEN lease_owner ELSE NULL END,
		    lease_until=CASE WHEN $2='SUBMITTED' THEN lease_until ELSE NULL END,
	    next_retry_at=CASE WHEN $2='RETRY_WAIT' THEN $6::timestamptz ELSE NULL::timestamptz END
		WHERE event_id=$1 AND status=$3 AND version=$4 AND fencing_token=$5
		RETURNING version`, transition.EventID, string(transition.To), string(transition.From),
		transition.ExpectedVersion, transition.FencingToken, transition.NextRetryAt).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, orchestration.ErrStaleLease
	}
	if err != nil {
		return 0, fmt.Errorf("postgres lifecycle: compare-and-swap transition: %w", err)
	}
	if transition.RecordAttempt || transition.To == contracts.StatusSubmitted || transition.From == contracts.StatusSubmitted || transition.EngineResult != nil {
		if err := s.recordAttempt(ctx, tx, transition); err != nil {
			return 0, err
		}
	}
	if transition.To == contracts.StatusSubmitted || transition.From == contracts.StatusSubmitted || transition.EngineResult != nil {
		if err := s.recordSubmission(ctx, tx, transition); err != nil {
			return 0, err
		}
	}
	if transition.RecordDeadLetter {
		if err := s.recordDeadLetter(ctx, tx, transition); err != nil {
			return 0, err
		}
	}
	if transition.EnqueueOutboxNotify {
		if err := s.enqueueTerminalNotification(ctx, tx, transition); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("postgres lifecycle: commit transition: %w", err)
	}
	return version, nil
}

func (s *LifecycleStore) enqueueTerminalNotification(ctx context.Context, tx pgx.Tx, transition orchestration.EventTransition) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO outbox_messages (
			id, event_id, destination, payload, status, attempt_count,
			next_retry_at, created_at, idempotency_key, traceparent
		)
		SELECT $1, q.event_id, cs.notification_url,
		       jsonb_build_object('event_id', q.event_id, 'event_type', q.event_type,
		         'status', q.status, 'correlation_id', q.correlation_id,
	         'occurred_at', q.occurred_at),
		       'PENDING', 0, NOW(), NOW(), q.event_id || ':' || q.status,
		       COALESCE(q.envelope->'metadata'->>'traceparent', '')
		FROM inbox_events q
		JOIN connected_systems cs ON cs.tenant_id=q.tenant_id
		  AND cs.company_id=q.company_id AND cs.source_system=q.source_system
		WHERE q.event_id=$2 AND cs.notification_url IS NOT NULL
		ON CONFLICT (destination, idempotency_key) DO NOTHING`, uuid.NewString(), transition.EventID)
	if err != nil {
		return fmt.Errorf("postgres lifecycle: enqueue terminal notification: %w", err)
	}
	return nil
}

func (s *LifecycleStore) recordDeadLetter(ctx context.Context, tx pgx.Tx, transition orchestration.EventTransition) error {
	if transition.FailureCode == "" {
		return errors.New("postgres lifecycle: dead-letter transition requires a failure code")
	}
	failureClass := transition.FailureClass
	if failureClass == "" {
		failureClass = "unknown"
	}
	failureMessage := transition.FailureMessage
	if failureMessage == "" {
		failureMessage = transition.FailureCode
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO dead_letter_events (
			id, event_id, reason, attempt_count, failure_class, failure_code,
			failure_message, attempt_history, created_at
		)
		SELECT $1, $2, $3, $4, $5, $6, $7,
		       COALESCE(jsonb_agg(jsonb_build_object(
				'attempt_no', a.attempt_no, 'stage', a.stage, 'outcome', a.outcome,
				'error_class', a.error_class, 'error_message', a.error_message,
				'correlation_id', a.correlation_id, 'started_at', a.started_at,
				'finished_at', a.finished_at
		       ) ORDER BY a.attempt_no), '[]'::jsonb), NOW()
		FROM event_processing_attempts a
		WHERE a.event_id=$2`,
		uuid.NewString(), transition.EventID, failureMessage, transition.AttemptCount,
		failureClass, transition.FailureCode, failureMessage)
	if err != nil {
		return fmt.Errorf("postgres lifecycle: record dead letter: %w", err)
	}
	return nil
}

func (s *LifecycleStore) recordAttempt(ctx context.Context, tx pgx.Tx, transition orchestration.EventTransition) error {
	var correlationID string
	if err := tx.QueryRow(ctx, `SELECT correlation_id FROM inbox_events WHERE event_id=$1`, transition.EventID).Scan(&correlationID); err != nil {
		return fmt.Errorf("postgres lifecycle: load correlation ID: %w", err)
	}
	var errorClass, errorMessage any
	if transition.FailureClass != "" {
		errorClass = transition.FailureClass
	}
	if transition.FailureMessage != "" {
		if transition.FailureCode != "" {
			errorMessage = transition.FailureCode + ": " + transition.FailureMessage
		} else {
			errorMessage = transition.FailureMessage
		}
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO event_processing_attempts (
			id, event_id, attempt_no, stage, outcome, error_class, error_message,
			correlation_id, started_at, finished_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,NOW(),NOW())`,
		uuid.NewString(), transition.EventID, transition.AttemptCount,
		string(transition.To), string(transition.To), errorClass, errorMessage, correlationID)
	if err != nil {
		return fmt.Errorf("postgres lifecycle: record processing attempt: %w", err)
	}
	return nil
}

func (s *LifecycleStore) recordSubmission(ctx context.Context, tx pgx.Tx, transition orchestration.EventTransition) error {
	var idempotencyKey, currency string
	var amount *string
	if err := tx.QueryRow(ctx, `
		SELECT q.idempotency_key,
		       (SELECT n.canonical_event #>> '{totals,total,amount}'
		        FROM normalization_records n WHERE n.event_id=q.event_id
		        ORDER BY n.created_at DESC LIMIT 1),
	       (SELECT n.canonical_event #>> '{currency}'
	        FROM normalization_records n WHERE n.event_id=q.event_id
	        ORDER BY n.created_at DESC LIMIT 1)
		FROM inbox_events q WHERE q.event_id=$1`, transition.EventID).
		Scan(&idempotencyKey, &amount, &currency); err != nil {
		return fmt.Errorf("postgres lifecycle: load idempotency key: %w", err)
	}
	status := string(transition.To)
	var entryID, entryNumber, failureClass any
	response := map[string]any{}
	if transition.MappingID != uuid.Nil {
		response["mapping_id"] = transition.MappingID.String()
		response["mapping_version"] = transition.MappingVersion
	}
	if transition.FailureCode != "" {
		response["failure_code"] = transition.FailureCode
	}
	if transition.FailureMessage != "" {
		response["message"] = transition.FailureMessage
	}
	if transition.EngineResult != nil {
		result := transition.EngineResult
		if result.Status != "" {
			status = string(result.Status)
		}
		if parsed, err := uuid.Parse(result.EntryID); err == nil {
			entryID = parsed
		}
		if result.EntryNumber != "" {
			entryNumber = result.EntryNumber
		}
		if result.FailureClass != "" {
			failureClass = result.FailureClass
		}
		if result.Status == port.StatusPosted && result.Amount.IsPositive() && result.Currency != "" {
			engineAmount := result.Amount.String()
			amount = &engineAmount
			currency = result.Currency
		}
		response["failure_code"] = result.FailureCode
		response["message"] = result.Message
	}
	encoded, err := json.Marshal(response)
	if err != nil {
		return fmt.Errorf("postgres lifecycle: encode engine response: %w", err)
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO engine_submissions (
			id, event_id, idempotency_key, engine_entry_id, entry_number,
			status, failure_class, response_summary, amount, currency, submitted_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9,$10,NOW(),NOW())`,
		uuid.NewString(), transition.EventID, idempotencyKey, entryID, entryNumber,
		status, failureClass, string(encoded), amount, nullableText(currency))
	if err != nil {
		return fmt.Errorf("postgres lifecycle: record engine submission: %w", err)
	}
	return nil
}

func (s *LifecycleStore) SaveCanonicalEvent(ctx context.Context, event contracts.EconomicEvent, validationOK bool, validationErrors []byte) error {
	if s == nil || s.pool == nil || event.Envelope.EventID == "" {
		return errors.New("postgres lifecycle: store and canonical event ID are required")
	}
	canonical, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("postgres lifecycle: encode canonical event: %w", err)
	}
	if len(validationErrors) == 0 {
		validationErrors = []byte("[]")
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO normalization_records (id, event_id, schema_version, validation_ok, canonical_event, errors, created_at)
		VALUES ($1,$2,$3,$4,$5::jsonb,$6::jsonb,NOW())`,
		uuid.NewString(), event.Envelope.EventID, event.Envelope.SchemaVersion,
		validationOK, string(canonical), string(validationErrors))
	if err != nil {
		return fmt.Errorf("postgres lifecycle: persist canonical event: %w", err)
	}
	return nil
}
