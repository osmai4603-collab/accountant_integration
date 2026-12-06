package ingestion

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/ingestion"
)

type InboxStore struct {
	pool *pgxpool.Pool
}

type existingInboxEvent struct{ id, correlation, digest string }

func NewInboxStore(pool *pgxpool.Pool) (*InboxStore, error) {
	if pool == nil {
		return nil, errors.New("postgres inbox: pool is required")
	}
	return &InboxStore{pool: pool}, nil
}

func (s *InboxStore) Save(ctx context.Context, event ingestion.InboxEvent) (ingestion.SaveResult, error) {
	if s == nil || s.pool == nil {
		return ingestion.SaveResult{}, errors.New("postgres inbox: store is not configured")
	}
	companyID, err := uuid.Parse(event.Envelope.CompanyID)
	if err != nil {
		return ingestion.SaveResult{}, fmt.Errorf("postgres inbox: invalid company ID: %w", err)
	}
	envelope, err := json.Marshal(event.Envelope)
	if err != nil {
		return ingestion.SaveResult{}, fmt.Errorf("postgres inbox: encode envelope: %w", err)
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return ingestion.SaveResult{}, fmt.Errorf("postgres inbox: begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		INSERT INTO inbox_events (
			event_id, event_type, schema_version, tenant_id, company_id, ledger_id,
			source_system, source_event_id, correlation_id, idempotency_key,
			occurred_at, effective_at, received_at, status, raw_payload, envelope,
			payload_digest, raw_payload_bytes, ordering_key
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,'ACCEPTED',$14::jsonb,$15::jsonb,$16,$17,$18)
		ON CONFLICT DO NOTHING`,
		event.Envelope.EventID, event.Envelope.EventType, event.Envelope.SchemaVersion,
		event.Envelope.TenantID, companyID, event.Envelope.LedgerID,
		event.Envelope.SourceSystem, event.Envelope.SourceEventID,
		event.Envelope.CorrelationID, event.Envelope.IdempotencyKey,
		event.Envelope.OccurredAt, event.Envelope.EffectiveAt, event.Envelope.ReceivedAt,
		string(event.RawPayload), string(envelope), event.PayloadDigest, event.RawPayload, nullableText(event.OrderingKey),
	)
	if err != nil {
		return ingestion.SaveResult{}, fmt.Errorf("postgres inbox: insert event: %w", err)
	}
	if tag.RowsAffected() == 1 {
		if err := tx.Commit(ctx); err != nil {
			return ingestion.SaveResult{}, fmt.Errorf("postgres inbox: commit event: %w", err)
		}
		return ingestion.SaveResult{EventID: event.Envelope.EventID, CorrelationID: event.Envelope.CorrelationID}, nil
	}

	rows, err := tx.Query(ctx, `
		SELECT event_id, correlation_id, payload_digest
		FROM inbox_events
		WHERE (tenant_id=$1 AND company_id=$2 AND source_system=$3 AND event_type=$4 AND idempotency_key=$5)
		   OR (source_system=$3 AND source_event_id=$6)
		ORDER BY received_at ASC
		LIMIT 2`, event.Envelope.TenantID, companyID,
		event.Envelope.SourceSystem, event.Envelope.EventType,
		event.Envelope.IdempotencyKey, event.Envelope.SourceEventID)
	if err != nil {
		return ingestion.SaveResult{}, fmt.Errorf("postgres inbox: find idempotent event: %w", err)
	}
	var matches []existingInboxEvent
	for rows.Next() {
		var match existingInboxEvent
		if err := rows.Scan(&match.id, &match.correlation, &match.digest); err != nil {
			rows.Close()
			return ingestion.SaveResult{}, fmt.Errorf("postgres inbox: scan idempotent event: %w", err)
		}
		matches = append(matches, match)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return ingestion.SaveResult{}, fmt.Errorf("postgres inbox: read idempotent event: %w", err)
	}
	duplicate, err := classifyDuplicate(matches, event.PayloadDigest)
	if err != nil {
		return ingestion.SaveResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ingestion.SaveResult{}, fmt.Errorf("postgres inbox: commit duplicate check: %w", err)
	}
	return duplicate, nil
}

func classifyDuplicate(matches []existingInboxEvent, digest string) (ingestion.SaveResult, error) {
	if len(matches) != 1 || matches[0].digest != digest {
		return ingestion.SaveResult{}, ingestion.ErrIdempotencyConflict
	}
	return ingestion.SaveResult{EventID: matches[0].id, CorrelationID: matches[0].correlation, Duplicate: true}, nil
}

func nullableText(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
