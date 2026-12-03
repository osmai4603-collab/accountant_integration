package orchestration

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/derivation"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/gateway"
)

// UFISPostingMember is one idempotent engine command in an ADQ-07 group. A
// derived event may own multiple members when its accounting mapping is 1-to-N.
type UFISPostingMember struct {
	DerivedEventID     uuid.UUID
	CommandKey         string
	Command            gateway.EngineCommand
	MappingID          string
	MappingVersion     string
	RuleID             string
	RuleVersion        string
	KnowledgeReleaseID string
	EngineEntryID      string
	Status             string
}

type UFISPostingSet struct {
	ID            uuid.UUID
	ParentEventID string
	Policy        contracts.PostingPolicy
	Status        string
	Version       int64
	FencingToken  int64
	FailureCode   string
	Members       []UFISPostingMember
}

type UFISPostingAttempt struct {
	ID             uuid.UUID
	DerivedEventID *uuid.UUID
	Operation      string
	IdempotencyKey string
	EngineEntryID  string
	ResultStatus   string
	FailureCode    string
	OccurredAt     time.Time
}

// UFISPostingMutation advances a member and its group in the same transaction
// as the parent compare-and-swap and terminal outbox notification.
type UFISPostingMutation struct {
	SetID              uuid.UUID
	ExpectedSetVersion int64
	SetTo              string
	FailureCode        string
	CommandKey         string
	MemberFrom         string
	MemberTo           string
	EngineEntryID      string
	Attempt            *UFISPostingAttempt
	ParentTo           contracts.EventStatus
	NextRetryAt        time.Time
	ReconcileParent    bool
}

type UFISPostingCommit struct {
	ParentVersion int64
	ParentStatus  contracts.EventStatus
	SetVersion    int64
}

// UFISPostingStore owns durable replay and atomic ADQ-07 state changes.
type UFISPostingStore interface {
	HasParent(ctx context.Context, parentEventID string) (bool, error)
	Ensure(ctx context.Context, item WorkItem, set UFISPostingSet) (UFISPostingSet, int64, error)
	GetByParent(ctx context.Context, parentEventID string) ([]UFISPostingSet, error)
	Apply(ctx context.Context, item WorkItem, mutation UFISPostingMutation) (UFISPostingCommit, error)
}

type UFISRuleStore interface {
	SaveEvaluationAndStatus(ctx context.Context, evaluation contracts.RuleEvaluation) error
	LoadEvaluations(ctx context.Context, parentEventID string) (map[string]contracts.RuleEvaluation, error)
}

type UFISDerivationStore interface {
	Save(ctx context.Context, result derivation.DerivationResult) error
	HasParent(ctx context.Context, parentEventID string) (bool, error)
	Load(ctx context.Context, parentEventID string) (derivation.DerivationResult, bool, error)
}
