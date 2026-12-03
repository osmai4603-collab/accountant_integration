package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/gateway"
	"github.com/osmai4603-collab/accountant_integration/internal/orchestration"
)

// HasParent identifies UFIS-owned inbox work even when the worker allowlist
// changes between deployments.
func (s *PostingSetStore) HasParent(ctx context.Context, parentEventID string) (bool, error) {
	if s == nil || s.pool == nil || strings.TrimSpace(parentEventID) == "" {
		return false, errors.New("postgres posting set: store and parent event ID are required")
	}
	var exists bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM posting_sets WHERE parent_event_id=$1)`, parentEventID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("postgres posting set: check parent: %w", err)
	}
	return exists, nil
}

// Ensure takes a fencing-guarded lease on one group, creates all mapped
// commands atomically, and returns the bumped parent version. Repeated calls
// are safe and preserve progressed member states.
func (s *PostingSetStore) Ensure(ctx context.Context, item orchestration.WorkItem, set orchestration.UFISPostingSet) (orchestration.UFISPostingSet, int64, error) {
	if s == nil || s.pool == nil || set.ID == uuid.Nil || set.ParentEventID != item.Envelope.EventID || !set.Policy.Valid() || len(set.Members) == 0 {
		return orchestration.UFISPostingSet{}, 0, errors.New("postgres posting set: invalid UFIS group")
	}
	if item.Version < 1 || item.FencingToken < 1 {
		return orchestration.UFISPostingSet{}, 0, errors.New("postgres posting set: parent version and fencing token are required")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return orchestration.UFISPostingSet{}, 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var parentVersion int64
	err = tx.QueryRow(ctx, `UPDATE inbox_events SET version=version+1,updated_at=NOW()
		WHERE event_id=$1 AND status=$2 AND version=$3 AND fencing_token=$4
		RETURNING version`, item.Envelope.EventID, string(item.Status), item.Version, item.FencingToken).Scan(&parentVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return orchestration.UFISPostingSet{}, 0, orchestration.ErrStaleLease
	}
	if err != nil {
		return orchestration.UFISPostingSet{}, 0, fmt.Errorf("postgres posting set: fence parent: %w", err)
	}
	inserted, err := tx.Exec(ctx, `INSERT INTO posting_sets(id,parent_event_id,policy,status,version,fencing_token)
		VALUES($1,$2,$3,'PENDING',1,$4) ON CONFLICT(id) DO NOTHING`, set.ID, set.ParentEventID, string(set.Policy), item.FencingToken)
	if err != nil {
		return orchestration.UFISPostingSet{}, 0, fmt.Errorf("postgres posting set: create group: %w", err)
	}
	if inserted.RowsAffected() == 0 {
		var parentID, policy string
		if err := tx.QueryRow(ctx, `SELECT parent_event_id,policy FROM posting_sets WHERE id=$1 FOR UPDATE`, set.ID).Scan(&parentID, &policy); err != nil {
			return orchestration.UFISPostingSet{}, 0, err
		}
		if parentID != set.ParentEventID || policy != string(set.Policy) {
			return orchestration.UFISPostingSet{}, 0, ErrPostingSetConflict
		}
		if _, err := tx.Exec(ctx, `UPDATE posting_sets SET fencing_token=$2,version=version+1,updated_at=NOW() WHERE id=$1`, set.ID, item.FencingToken); err != nil {
			return orchestration.UFISPostingSet{}, 0, err
		}
	}
	seen := make(map[string]uuid.UUID, len(set.Members))
	children := make(map[uuid.UUID]struct{})
	for _, member := range set.Members {
		if member.DerivedEventID == uuid.Nil || strings.TrimSpace(member.CommandKey) == "" {
			return orchestration.UFISPostingSet{}, 0, errors.New("postgres posting set: member requires a derived event and command key")
		}
		if _, exists := seen[member.CommandKey]; exists {
			return orchestration.UFISPostingSet{}, 0, ErrPostingSetConflict
		}
		seen[member.CommandKey] = member.DerivedEventID
		children[member.DerivedEventID] = struct{}{}
		initialStatus := member.Status
		if initialStatus == "" {
			initialStatus = "PENDING"
		}
		if initialStatus != "PENDING" && initialStatus != "DEFERRED" && initialStatus != "NOT_APPLICABLE" {
			return orchestration.UFISPostingSet{}, 0, fmt.Errorf("postgres posting set: invalid initial member status %q", initialStatus)
		}
		payload := []byte("{}")
		if member.Command.IdempotencyKey != "" {
			if member.Command.IdempotencyKey != member.CommandKey || member.MappingID == "" || member.MappingVersion == "" || member.RuleID == "" || member.RuleVersion == "" || member.KnowledgeReleaseID == "" {
				return orchestration.UFISPostingSet{}, 0, errors.New("postgres posting set: command requires stable key and pinned mapping/rule provenance")
			}
			payload, err = json.Marshal(member.Command)
			if err != nil {
				return orchestration.UFISPostingSet{}, 0, err
			}
		}
		var releaseID any
		if member.KnowledgeReleaseID != "" {
			parsed, parseErr := uuid.Parse(member.KnowledgeReleaseID)
			if parseErr != nil {
				return orchestration.UFISPostingSet{}, 0, parseErr
			}
			releaseID = parsed
		}
		_, err := tx.Exec(ctx, `INSERT INTO posting_set_members(posting_set_id,derived_event_id,command_key,command_payload,
			mapping_id,mapping_version,rule_id,rule_version,knowledge_release_id,status)
			VALUES($1,$2,$3,$4::jsonb,$5,$6,$7,$8,$9,$10) ON CONFLICT(posting_set_id,command_key) DO NOTHING`, set.ID,
			member.DerivedEventID, member.CommandKey, string(payload), member.MappingID, member.MappingVersion, member.RuleID,
			member.RuleVersion, releaseID, initialStatus)
		if err != nil {
			return orchestration.UFISPostingSet{}, 0, fmt.Errorf("postgres posting set: insert member: %w", err)
		}
		var storedDerived uuid.UUID
		var storedPayload []byte
		var storedMappingID, storedMappingVersion, storedRuleID, storedRuleVersion string
		var storedReleaseID *uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT derived_event_id,command_payload,mapping_id,mapping_version,rule_id,rule_version,knowledge_release_id
			FROM posting_set_members WHERE posting_set_id=$1 AND command_key=$2`, set.ID, member.CommandKey).
			Scan(&storedDerived, &storedPayload, &storedMappingID, &storedMappingVersion, &storedRuleID, &storedRuleVersion, &storedReleaseID); err != nil {
			return orchestration.UFISPostingSet{}, 0, err
		}
		var storedCommand gateway.EngineCommand
		if len(storedPayload) > 0 && string(storedPayload) != "{}" {
			if err := json.Unmarshal(storedPayload, &storedCommand); err != nil {
				return orchestration.UFISPostingSet{}, 0, err
			}
		}
		commandMatches := string(storedPayload) == "{}" && member.Command.IdempotencyKey == ""
		if member.Command.IdempotencyKey != "" {
			storedCanonical, marshalErr := json.Marshal(storedCommand)
			commandMatches = marshalErr == nil && bytes.Equal(storedCanonical, payload)
		}
		if storedDerived != member.DerivedEventID || !commandMatches || storedMappingID != member.MappingID ||
			storedMappingVersion != member.MappingVersion || storedRuleID != member.RuleID || storedRuleVersion != member.RuleVersion ||
			!sameUUIDPtr(storedReleaseID, releaseIDPtr(releaseID)) {
			return orchestration.UFISPostingSet{}, 0, ErrPostingSetConflict
		}
	}
	var memberCount int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM posting_set_members WHERE posting_set_id=$1`, set.ID).Scan(&memberCount); err != nil {
		return orchestration.UFISPostingSet{}, 0, err
	}
	if memberCount != len(seen) {
		return orchestration.UFISPostingSet{}, 0, ErrPostingSetConflict
	}
	for childID := range children {
		tag, err := tx.Exec(ctx, `UPDATE derived_financial_events SET posting_set_id=$2,posting_policy=$3,updated_at=NOW()
			WHERE derived_event_id=$1 AND parent_event_id=$4 AND (posting_set_id IS NULL OR posting_set_id=$2)
			AND (posting_policy IS NULL OR posting_policy=$3)`, childID, set.ID, string(set.Policy), set.ParentEventID)
		if err != nil {
			return orchestration.UFISPostingSet{}, 0, fmt.Errorf("postgres posting set: attach derived event: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return orchestration.UFISPostingSet{}, 0, ErrPostingSetConflict
		}
	}
	loaded, err := loadUFISPostingSet(ctx, tx, set.ID)
	if err != nil {
		return orchestration.UFISPostingSet{}, 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return orchestration.UFISPostingSet{}, 0, fmt.Errorf("postgres posting set: commit group: %w", err)
	}
	return loaded, parentVersion, nil
}

// GetByParent loads every ADQ-07 group. A parent may contain separate ATOMIC
// and INDEPENDENT groups, and one derived event may have multiple command rows.
func (s *PostingSetStore) GetByParent(ctx context.Context, parentEventID string) ([]orchestration.UFISPostingSet, error) {
	if s == nil || s.pool == nil || strings.TrimSpace(parentEventID) == "" {
		return nil, errors.New("postgres posting set: store and parent event ID are required")
	}
	rows, err := s.pool.Query(ctx, `SELECT id FROM posting_sets WHERE parent_event_id=$1 ORDER BY id`, parentEventID)
	if err != nil {
		return nil, fmt.Errorf("postgres posting set: list parent groups: %w", err)
	}
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	sets := make([]orchestration.UFISPostingSet, 0, len(ids))
	for _, id := range ids {
		set, err := loadUFISPostingSet(ctx, s.pool, id)
		if err != nil {
			return nil, err
		}
		sets = append(sets, set)
	}
	return sets, nil
}

// Apply changes a member/group and parent under the parent version, lease
// token, and posting-set version in one transaction.
func (s *PostingSetStore) Apply(ctx context.Context, item orchestration.WorkItem, mutation orchestration.UFISPostingMutation) (orchestration.UFISPostingCommit, error) {
	if s == nil || s.pool == nil || mutation.SetID == uuid.Nil || mutation.ExpectedSetVersion < 1 || item.Version < 1 || item.FencingToken < 1 {
		return orchestration.UFISPostingCommit{}, errors.New("postgres posting set: invalid atomic mutation")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return orchestration.UFISPostingCommit{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var currentStatus string
	var currentVersion, currentFence int64
	if err := tx.QueryRow(ctx, `SELECT status,version,fencing_token FROM inbox_events WHERE event_id=$1 FOR UPDATE`, item.Envelope.EventID).
		Scan(&currentStatus, &currentVersion, &currentFence); err != nil {
		return orchestration.UFISPostingCommit{}, err
	}
	if currentStatus != string(item.Status) || currentVersion != item.Version || currentFence != item.FencingToken {
		return orchestration.UFISPostingCommit{}, orchestration.ErrStaleLease
	}
	var setVersion, setFence int64
	if err := tx.QueryRow(ctx, `SELECT version,fencing_token FROM posting_sets WHERE id=$1 AND parent_event_id=$2 FOR UPDATE`, mutation.SetID, item.Envelope.EventID).
		Scan(&setVersion, &setFence); err != nil {
		return orchestration.UFISPostingCommit{}, err
	}
	if setVersion != mutation.ExpectedSetVersion || setFence != item.FencingToken {
		return orchestration.UFISPostingCommit{}, ErrPostingSetConflict
	}
	if mutation.CommandKey != "" {
		var childID uuid.UUID
		var memberStatus string
		if err := tx.QueryRow(ctx, `SELECT derived_event_id,status FROM posting_set_members WHERE posting_set_id=$1 AND command_key=$2 FOR UPDATE`, mutation.SetID, mutation.CommandKey).
			Scan(&childID, &memberStatus); err != nil {
			return orchestration.UFISPostingCommit{}, err
		}
		if memberStatus != mutation.MemberFrom {
			return orchestration.UFISPostingCommit{}, ErrPostingSetConflict
		}
		tag, err := tx.Exec(ctx, `UPDATE posting_set_members SET status=$3,
			engine_entry_id=CASE WHEN $4='' THEN engine_entry_id ELSE $4 END,updated_at=NOW()
			WHERE posting_set_id=$1 AND command_key=$2 AND status=$5`, mutation.SetID, mutation.CommandKey,
			mutation.MemberTo, mutation.EngineEntryID, mutation.MemberFrom)
		if err != nil || tag.RowsAffected() != 1 {
			if err != nil {
				return orchestration.UFISPostingCommit{}, err
			}
			return orchestration.UFISPostingCommit{}, ErrPostingSetConflict
		}
		if err := updateDerivedStatusFromMembers(ctx, tx, childID, mutation.SetID); err != nil {
			return orchestration.UFISPostingCommit{}, err
		}
	}
	if mutation.Attempt != nil {
		if err := insertUFISAttempt(ctx, tx, mutation.SetID, *mutation.Attempt); err != nil {
			return orchestration.UFISPostingCommit{}, err
		}
	}
	setTo := mutation.SetTo
	if setTo == "" {
		if err := tx.QueryRow(ctx, `SELECT status FROM posting_sets WHERE id=$1`, mutation.SetID).Scan(&setTo); err != nil {
			return orchestration.UFISPostingCommit{}, err
		}
	}
	var newSetVersion int64
	err = tx.QueryRow(ctx, `UPDATE posting_sets SET status=$2,failure_code=$3,version=version+1,updated_at=NOW()
		WHERE id=$1 AND version=$4 AND fencing_token=$5 RETURNING version`, mutation.SetID, setTo,
		mutation.FailureCode, mutation.ExpectedSetVersion, item.FencingToken).Scan(&newSetVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return orchestration.UFISPostingCommit{}, ErrPostingSetConflict
	}
	if err != nil {
		return orchestration.UFISPostingCommit{}, fmt.Errorf("postgres posting set: update group: %w", err)
	}
	var nextRetry any
	if mutation.ParentTo == contracts.StatusRetryWait {
		if mutation.NextRetryAt.IsZero() {
			return orchestration.UFISPostingCommit{}, errors.New("postgres posting set: retry transition requires next retry time")
		}
		nextRetry = mutation.NextRetryAt
	}
	parentTo := item.Status
	if mutation.ParentTo != "" {
		parentTo = mutation.ParentTo
	} else if mutation.ReconcileParent {
		parentTo, err = aggregateUFISParentStatus(ctx, tx, item.Envelope.EventID, item.Status)
		if err != nil {
			return orchestration.UFISPostingCommit{}, err
		}
	}
	if parentTo != item.Status {
		if err := contracts.ValidateTransition(item.Status, parentTo); err != nil {
			return orchestration.UFISPostingCommit{}, err
		}
	}
	var parentVersion int64
	err = tx.QueryRow(ctx, `UPDATE inbox_events SET status=$2,version=version+1,updated_at=NOW(),
		next_retry_at=CASE WHEN $2='RETRY_WAIT' THEN $3::timestamptz ELSE NULL::timestamptz END,
		lease_owner=CASE WHEN $2='RETRY_WAIT' THEN NULL ELSE lease_owner END,
		lease_until=CASE WHEN $2='RETRY_WAIT' THEN NULL ELSE lease_until END
		WHERE event_id=$1 AND status=$4 AND version=$5 AND fencing_token=$6 RETURNING version`,
		item.Envelope.EventID, string(parentTo), nextRetry, string(item.Status), item.Version, item.FencingToken).Scan(&parentVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return orchestration.UFISPostingCommit{}, orchestration.ErrStaleLease
	}
	if err != nil {
		return orchestration.UFISPostingCommit{}, fmt.Errorf("postgres posting set: update parent: %w", err)
	}
	if parentTo != item.Status && notificationStatus(parentTo) {
		if err := enqueueUFISNotification(ctx, tx, item.Envelope.EventID, parentTo); err != nil {
			return orchestration.UFISPostingCommit{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return orchestration.UFISPostingCommit{}, fmt.Errorf("postgres posting set: commit atomic mutation: %w", err)
	}
	return orchestration.UFISPostingCommit{ParentVersion: parentVersion, ParentStatus: parentTo, SetVersion: newSetVersion}, nil
}

func aggregateUFISParentStatus(ctx context.Context, tx pgx.Tx, parentID string, current contracts.EventStatus) (contracts.EventStatus, error) {
	var hasRecon, hasPartial, hasOpen, hasPosted, hasFailed bool
	err := tx.QueryRow(ctx, `SELECT
		bool_or(status='RECONCILIATION_REQUIRED' OR status='COMPENSATING'),
		bool_or(status='PARTIALLY_POSTED'),
		bool_or(status IN ('PENDING','SUBMITTING')),
		bool_or(status='POSTED'),
		bool_or(status='FAILED')
		FROM posting_sets WHERE parent_event_id=$1`, parentID).
		Scan(&hasRecon, &hasPartial, &hasOpen, &hasPosted, &hasFailed)
	if err != nil {
		return current, err
	}
	switch {
	case hasRecon:
		return contracts.StatusReconciliationRequired, nil
	case hasPartial || hasPosted && hasOpen:
		return contracts.StatusPartiallyPosted, nil
	case hasOpen:
		return current, nil
	case hasPosted && !hasFailed:
		return contracts.StatusPosted, nil
	case hasPosted:
		return contracts.StatusPartiallyPosted, nil
	case hasFailed:
		return contracts.StatusTerminalFailed, nil
	default:
		return current, nil
	}
}

func updateDerivedStatusFromMembers(ctx context.Context, tx pgx.Tx, childID, setID uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE derived_financial_events d SET derived_status=CASE
		WHEN EXISTS(SELECT 1 FROM posting_set_members m WHERE m.posting_set_id=$2 AND m.derived_event_id=$1 AND m.status='COMPENSATED')
		 AND NOT EXISTS(SELECT 1 FROM posting_set_members m WHERE m.posting_set_id=$2 AND m.derived_event_id=$1 AND m.status<>'COMPENSATED') THEN 'REVERSED'
		WHEN EXISTS(SELECT 1 FROM posting_set_members m WHERE m.posting_set_id=$2 AND m.derived_event_id=$1 AND m.status='FAILED')
		 AND NOT EXISTS(SELECT 1 FROM posting_set_members m WHERE m.posting_set_id=$2 AND m.derived_event_id=$1 AND m.status NOT IN ('POSTED','COMPENSATED','DEFERRED','NOT_APPLICABLE','FAILED')) THEN 'FAILED'
		WHEN NOT EXISTS(SELECT 1 FROM posting_set_members m WHERE m.posting_set_id=$2 AND m.derived_event_id=$1 AND m.status NOT IN ('POSTED','DEFERRED','NOT_APPLICABLE')) THEN
		 CASE WHEN EXISTS(SELECT 1 FROM posting_set_members m WHERE m.posting_set_id=$2 AND m.derived_event_id=$1 AND m.status='POSTED') THEN 'POSTED'
		      WHEN EXISTS(SELECT 1 FROM posting_set_members m WHERE m.posting_set_id=$2 AND m.derived_event_id=$1 AND m.status='DEFERRED') THEN 'DEFERRED'
		      ELSE 'NOT_APPLICABLE' END
		WHEN EXISTS(SELECT 1 FROM posting_set_members m WHERE m.posting_set_id=$2 AND m.derived_event_id=$1 AND m.status='SUBMITTED') THEN 'SUBMITTED'
		ELSE d.derived_status END,updated_at=NOW() WHERE d.derived_event_id=$1`, childID, setID)
	return err
}

func insertUFISAttempt(ctx context.Context, tx pgx.Tx, setID uuid.UUID, a orchestration.UFISPostingAttempt) error {
	if a.ID == uuid.Nil || (a.Operation != "SUBMIT" && a.Operation != "STATUS_LOOKUP" && a.Operation != "COMPENSATE") || strings.TrimSpace(a.IdempotencyKey) == "" || a.OccurredAt.IsZero() {
		return errors.New("postgres posting set: invalid UFIS attempt")
	}
	tag, err := tx.Exec(ctx, `INSERT INTO posting_set_attempts(id,posting_set_id,derived_event_id,operation,idempotency_key,engine_entry_id,result_status,failure_code,occurred_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT(posting_set_id,idempotency_key) DO NOTHING`, a.ID, setID, a.DerivedEventID, a.Operation, a.IdempotencyKey, a.EngineEntryID, a.ResultStatus, a.FailureCode, a.OccurredAt)
	if err != nil {
		return fmt.Errorf("postgres posting set: record UFIS attempt: %w", err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	var operation, entryID, result, failure string
	var derivedID *uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT operation,engine_entry_id,result_status,failure_code,derived_event_id FROM posting_set_attempts WHERE posting_set_id=$1 AND idempotency_key=$2`, setID, a.IdempotencyKey).
		Scan(&operation, &entryID, &result, &failure, &derivedID); err != nil {
		return err
	}
	if operation != a.Operation || entryID != a.EngineEntryID || result != a.ResultStatus || failure != a.FailureCode || !sameUUIDPtr(derivedID, a.DerivedEventID) {
		return ErrPostingSetConflict
	}
	return nil
}

type postingSetQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func loadUFISPostingSet(ctx context.Context, db postingSetQuerier, id uuid.UUID) (orchestration.UFISPostingSet, error) {
	var set orchestration.UFISPostingSet
	var policy string
	err := db.QueryRow(ctx, `SELECT id,parent_event_id,policy,status,version,fencing_token,failure_code FROM posting_sets WHERE id=$1`, id).
		Scan(&set.ID, &set.ParentEventID, &policy, &set.Status, &set.Version, &set.FencingToken, &set.FailureCode)
	if err != nil {
		return orchestration.UFISPostingSet{}, err
	}
	set.Policy = contracts.PostingPolicy(policy)
	rows, err := db.Query(ctx, `SELECT derived_event_id,command_key,command_payload,mapping_id,mapping_version,rule_id,rule_version,knowledge_release_id,engine_entry_id,status
		FROM posting_set_members WHERE posting_set_id=$1 ORDER BY command_key`, id)
	if err != nil {
		return orchestration.UFISPostingSet{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var member orchestration.UFISPostingMember
		var payload []byte
		var releaseID *uuid.UUID
		if err := rows.Scan(&member.DerivedEventID, &member.CommandKey, &payload, &member.MappingID, &member.MappingVersion, &member.RuleID, &member.RuleVersion,
			&releaseID, &member.EngineEntryID, &member.Status); err != nil {
			return orchestration.UFISPostingSet{}, err
		}
		if len(payload) > 0 && string(payload) != "{}" {
			if err := json.Unmarshal(payload, &member.Command); err != nil {
				return orchestration.UFISPostingSet{}, fmt.Errorf("postgres posting set: decode saved command: %w", err)
			}
		}
		if releaseID != nil {
			member.KnowledgeReleaseID = releaseID.String()
		}
		set.Members = append(set.Members, member)
	}
	return set, rows.Err()
}

func releaseIDPtr(value any) *uuid.UUID {
	parsed, ok := value.(uuid.UUID)
	if !ok {
		return nil
	}
	return &parsed
}

func notificationStatus(status contracts.EventStatus) bool {
	switch status {
	case contracts.StatusPosted, contracts.StatusNoFinancialImpact, contracts.StatusPartiallyPosted, contracts.StatusTerminalFailed, contracts.StatusEngineRejected:
		return true
	default:
		return false
	}
}

func enqueueUFISNotification(ctx context.Context, tx pgx.Tx, eventID string, status contracts.EventStatus) error {
	_, err := tx.Exec(ctx, `INSERT INTO outbox_messages(id,event_id,destination,payload,status,attempt_count,next_retry_at,created_at,idempotency_key)
		SELECT $1,q.event_id,cs.notification_url,jsonb_build_object('event_id',q.event_id,'event_type',q.event_type,
		'status',q.status,'correlation_id',q.correlation_id,'occurred_at',q.occurred_at),
		'PENDING',0,NOW(),NOW(),q.event_id || ':' || q.status
		FROM inbox_events q JOIN connected_systems cs ON cs.tenant_id=q.tenant_id AND cs.company_id=q.company_id AND cs.source_system=q.source_system
		WHERE q.event_id=$2 AND q.status=$3 AND cs.notification_url IS NOT NULL
		ON CONFLICT(destination,idempotency_key) DO NOTHING`, uuid.NewString(), eventID, string(status))
	if err != nil {
		return fmt.Errorf("postgres posting set: enqueue parent notification: %w", err)
	}
	return nil
}

var _ orchestration.UFISPostingStore = (*PostingSetStore)(nil)
