package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPostingSetStoreCreateReplayAndVersionGuard(t *testing.T) {
	pool := newIsolatedIntegrationDB(t)
	ctx := context.Background()
	parent := "evt-posting-set-" + uuid.NewString()
	company := insertUfisParentEvent(t, pool, parent, "PROCESSING")
	release := insertUfisKnowledgeRelease(t, pool)
	decision := insertUfisDecision(t, pool, parent, release, "child-key", "SINGLE_DERIVATION", 1)
	child := insertDerivedEvent(t, pool, parent, company, release, decision, "child-key", 0)
	childID, _ := uuid.Parse(child)
	setID := uuid.New()
	store, err := NewPostingSetStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	set := PostingSet{ID: setID, ParentEventID: parent, Policy: "INDEPENDENT", Members: []PostingSetMember{{DerivedEventID: childID, CommandKey: "draft-a"}, {DerivedEventID: childID, CommandKey: "draft-b"}}}
	if err := store.Create(ctx, set); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if err := store.Create(ctx, set); err != nil {
		t.Fatalf("identical Create() replay error = %v", err)
	}
	loaded, err := store.Get(ctx, setID)
	if err != nil || loaded.Version != 1 || len(loaded.Members) != 2 {
		t.Fatalf("Get() = %+v, %v", loaded, err)
	}
	if _, err := store.TransitionSet(ctx, setID, 1, "PENDING", "SUBMITTING", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := store.TransitionSet(ctx, setID, 1, "PENDING", "POSTED", ""); !errors.Is(err, ErrPostingSetConflict) {
		t.Fatalf("stale version error = %v", err)
	}
	attempt := PostingSetAttempt{ID: uuid.New(), PostingSetID: setID, DerivedEventID: &childID, Operation: "SUBMIT", IdempotencyKey: "draft-a", ResultStatus: "IN_PROGRESS", OccurredAt: time.Now().UTC()}
	if err := store.RecordAttempt(ctx, attempt); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordAttempt(ctx, attempt); err != nil {
		t.Fatalf("identical attempt replay: %v", err)
	}
	conflict := attempt
	conflict.ResultStatus = "POSTED"
	if err := store.RecordAttempt(ctx, conflict); !errors.Is(err, ErrPostingSetConflict) {
		t.Fatalf("conflicting attempt error = %v", err)
	}
}
