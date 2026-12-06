package orchestration

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
)

var ErrPostingSetConflict = errors.New("postgres posting set: idempotency or version conflict")

type PostingSet struct {
	ID            uuid.UUID
	ParentEventID string
	Policy        contracts.PostingPolicy
	Status        string
	Version       int64
	FailureCode   string
	Members       []PostingSetMember
}

type PostingSetMember struct {
	DerivedEventID uuid.UUID
	CommandKey     string
	EngineEntryID  string
	Status         string
}

type PostingSetAttempt struct {
	ID             uuid.UUID
	PostingSetID   uuid.UUID
	DerivedEventID *uuid.UUID
	Operation      string
	IdempotencyKey string
	EngineEntryID  string
	ResultStatus   string
	FailureCode    string
	OccurredAt     time.Time
}

type PostingSetStore struct{ pool *pgxpool.Pool }

func NewPostingSetStore(pool *pgxpool.Pool) (*PostingSetStore, error) {
	if pool == nil {
		return nil, errors.New("postgres posting set: pool is required")
	}
	return &PostingSetStore{pool: pool}, nil
}

// Create persists one posting group and its stable command keys atomically.
func (s *PostingSetStore) Create(ctx context.Context, set PostingSet) error {
	if s == nil || s.pool == nil {
		return errors.New("postgres posting set: store is not configured")
	}
	if set.ID == uuid.Nil || strings.TrimSpace(set.ParentEventID) == "" || !set.Policy.Valid() || len(set.Members) == 0 {
		return errors.New("postgres posting set: invalid set")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `INSERT INTO posting_sets(id,parent_event_id,policy,status) VALUES($1,$2,$3,'PENDING') ON CONFLICT(id) DO NOTHING`, set.ID, set.ParentEventID, string(set.Policy))
	if err != nil {
		return fmt.Errorf("postgres posting set: create: %w", err)
	}
	if tag.RowsAffected() == 0 {
		var parent, policy string
		if err := tx.QueryRow(ctx, `SELECT parent_event_id,policy FROM posting_sets WHERE id=$1`, set.ID).Scan(&parent, &policy); err != nil {
			return err
		}
		if parent != set.ParentEventID || policy != string(set.Policy) {
			return ErrPostingSetConflict
		}
	}
	for _, member := range set.Members {
		if member.DerivedEventID == uuid.Nil || strings.TrimSpace(member.CommandKey) == "" {
			return errors.New("postgres posting set: member requires derived event and command key")
		}
		_, err = tx.Exec(ctx, `INSERT INTO posting_set_members(posting_set_id,derived_event_id,command_key,status) VALUES($1,$2,$3,'PENDING') ON CONFLICT(posting_set_id,command_key) DO NOTHING`, set.ID, member.DerivedEventID, member.CommandKey)
		if err != nil {
			return fmt.Errorf("postgres posting set: insert member: %w", err)
		}
		tag, err := tx.Exec(ctx, `UPDATE derived_financial_events SET posting_set_id=$2,posting_policy=$3 WHERE derived_event_id=$1 AND (posting_set_id IS NULL OR (posting_set_id=$2 AND posting_policy=$3))`, member.DerivedEventID, set.ID, string(set.Policy))
		if err != nil {
			return fmt.Errorf("postgres posting set: attach derived event: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return ErrPostingSetConflict
		}
	}
	return tx.Commit(ctx)
}

func (s *PostingSetStore) Get(ctx context.Context, id uuid.UUID) (PostingSet, error) {
	var set PostingSet
	err := s.pool.QueryRow(ctx, `SELECT id,parent_event_id,policy,status,version,failure_code FROM posting_sets WHERE id=$1`, id).
		Scan(&set.ID, &set.ParentEventID, &set.Policy, &set.Status, &set.Version, &set.FailureCode)
	if err != nil {
		return PostingSet{}, err
	}
	rows, err := s.pool.Query(ctx, `SELECT derived_event_id,command_key,engine_entry_id,status FROM posting_set_members WHERE posting_set_id=$1 ORDER BY derived_event_id`, id)
	if err != nil {
		return PostingSet{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var m PostingSetMember
		if err := rows.Scan(&m.DerivedEventID, &m.CommandKey, &m.EngineEntryID, &m.Status); err != nil {
			return PostingSet{}, err
		}
		set.Members = append(set.Members, m)
	}
	return set, rows.Err()
}

// RecordAttempt is idempotent by posting-set key and rejects conflicting replay evidence.
func (s *PostingSetStore) RecordAttempt(ctx context.Context, a PostingSetAttempt) error {
	if a.ID == uuid.Nil || a.PostingSetID == uuid.Nil || a.Operation != "SUBMIT" && a.Operation != "STATUS_LOOKUP" && a.Operation != "COMPENSATE" || strings.TrimSpace(a.IdempotencyKey) == "" || a.OccurredAt.IsZero() {
		return errors.New("postgres posting set: invalid attempt")
	}
	tag, err := s.pool.Exec(ctx, `INSERT INTO posting_set_attempts(id,posting_set_id,derived_event_id,operation,idempotency_key,engine_entry_id,result_status,failure_code,occurred_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT(posting_set_id,idempotency_key) DO NOTHING`, a.ID, a.PostingSetID, a.DerivedEventID, a.Operation, a.IdempotencyKey, a.EngineEntryID, a.ResultStatus, a.FailureCode, a.OccurredAt)
	if err != nil {
		return fmt.Errorf("postgres posting set: record attempt: %w", err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	var operation, result, entry, failure string
	var derived *uuid.UUID
	err = s.pool.QueryRow(ctx, `SELECT operation,result_status,engine_entry_id,failure_code,derived_event_id FROM posting_set_attempts WHERE posting_set_id=$1 AND idempotency_key=$2`, a.PostingSetID, a.IdempotencyKey).Scan(&operation, &result, &entry, &failure, &derived)
	if err != nil {
		return err
	}
	if operation != a.Operation || result != a.ResultStatus || entry != a.EngineEntryID || failure != a.FailureCode || !sameUUIDPtr(derived, a.DerivedEventID) {
		return ErrPostingSetConflict
	}
	return nil
}

func sameUUIDPtr(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// TransitionMember atomically updates member and derived status and advances the set version.
func (s *PostingSetStore) TransitionMember(ctx context.Context, setID uuid.UUID, commandKey string, expectedVersion int64, from, to, entryID string) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var version int64
	if err := tx.QueryRow(ctx, `SELECT version FROM posting_sets WHERE id=$1 FOR UPDATE`, setID).Scan(&version); err != nil {
		return 0, err
	}
	if version != expectedVersion {
		return 0, ErrPostingSetConflict
	}
	var eventID uuid.UUID
	var current string
	if err := tx.QueryRow(ctx, `SELECT derived_event_id,status FROM posting_set_members WHERE posting_set_id=$1 AND command_key=$2 FOR UPDATE`, setID, commandKey).Scan(&eventID, &current); err != nil {
		return 0, err
	}
	if current == to {
		return version, nil
	}
	if current != from {
		return 0, ErrPostingSetConflict
	}
	tag, err := tx.Exec(ctx, `UPDATE posting_set_members SET status=$3,engine_entry_id=CASE WHEN $4='' THEN engine_entry_id ELSE $4 END,updated_at=NOW() WHERE posting_set_id=$1 AND command_key=$2`, setID, commandKey, to, entryID)
	if err != nil {
		return 0, err
	}
	if tag.RowsAffected() != 1 {
		return 0, ErrPostingSetConflict
	}
	derivedStatus := to
	if to == "COMPENSATED" {
		derivedStatus = string(contracts.DerivedStatusReversed)
	}
	if _, err = tx.Exec(ctx, `UPDATE derived_financial_events SET derived_status=$2,updated_at=NOW() WHERE derived_event_id=$1 AND NOT EXISTS (SELECT 1 FROM posting_set_members WHERE derived_event_id=$1 AND status NOT IN ('POSTED','COMPENSATED','DEFERRED','NOT_APPLICABLE'))`, eventID, derivedStatus); err != nil {
		return 0, err
	}
	if _, err = tx.Exec(ctx, `UPDATE posting_sets SET version=version+1,updated_at=NOW() WHERE id=$1`, setID); err != nil {
		return 0, err
	}
	if err = tx.Commit(ctx); err != nil {
		return 0, err
	}
	return version + 1, nil
}

func (s *PostingSetStore) TransitionSet(ctx context.Context, id uuid.UUID, expectedVersion int64, from, to, failure string) (int64, error) {
	if from == "" || to == "" {
		return 0, errors.New("postgres posting set: source and target status required")
	}
	tag, err := s.pool.Exec(ctx, `UPDATE posting_sets SET status=$3,failure_code=$4,version=version+1,updated_at=NOW() WHERE id=$1 AND version=$2 AND status=$5`, id, expectedVersion, to, failure, from)
	if err != nil {
		return 0, err
	}
	if tag.RowsAffected() != 1 {
		return 0, ErrPostingSetConflict
	}
	return expectedVersion + 1, nil
}

var _ = pgx.ErrNoRows
