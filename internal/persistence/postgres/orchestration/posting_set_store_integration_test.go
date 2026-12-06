package orchestration

import (
	"context"
	"errors"
	testutil "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/testutil"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
	"github.com/osmai4603-collab/accountant_integration/internal/orchestration"
)

func TestPostingSetStoreCreateReplayAndVersionGuard(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	ctx := context.Background()
	parent := "evt-posting-set-" + uuid.NewString()
	company := testutil.InsertUFISParentEvent(t, pool, parent, "PROCESSING")
	release := testutil.InsertUFISKnowledgeRelease(t, pool)
	decision := testutil.InsertUFISDecision(t, pool, parent, release, "child-key", "SINGLE_DERIVATION", 1)
	child := testutil.InsertDerivedEvent(t, pool, parent, company, release, decision, "child-key", 0)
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

func TestUFISPostingStoreCommitsParentMembersOutboxAndFenceAtomically(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	ctx := context.Background()
	parent := "evt-atomic-posting-" + uuid.NewString()
	company := testutil.InsertUFISParentEvent(t, pool, parent, "PROCESSING")
	if _, err := pool.Exec(ctx, `UPDATE inbox_events SET version=4,fencing_token=2,lease_until=NOW()+INTERVAL '1 minute' WHERE event_id=$1`, parent); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO connected_systems(id,tenant_id,company_id,source_system,system_type,status,notification_url)
		VALUES($1,'tenant-p5',$2,'pos','POS','ACTIVE','https://notify.example.test')`, uuid.New(), uuid.MustParse(company)); err != nil {
		t.Fatal(err)
	}
	release := testutil.InsertUFISKnowledgeRelease(t, pool)
	decision := testutil.InsertUFISDecision(t, pool, parent, release, "child-key", "SINGLE_DERIVATION", 1)
	childID, err := uuid.Parse(testutil.InsertDerivedEvent(t, pool, parent, company, release, decision, "child-key", 0))
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewPostingSetStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	item := orchestration.WorkItem{Envelope: contracts.EventEnvelope{EventID: parent}, Status: contracts.StatusProcessing, Version: 4, FencingToken: 2, AttemptCount: 1}
	setID := uuid.New()
	makeMember := func(key string) orchestration.UFISPostingMember {
		return orchestration.UFISPostingMember{DerivedEventID: childID, CommandKey: key, Status: "PENDING",
			Command: port.EngineCommand{EventID: parent, CompanyID: uuid.MustParse(company), IdempotencyKey: key,
				SourceSystem: "pos", TransactionCurrency: "SAR"}, MappingID: "mapping-v1", MappingVersion: "1",
			RuleID: "rule-1", RuleVersion: "1", KnowledgeReleaseID: release}
	}
	set := orchestration.UFISPostingSet{ID: setID, ParentEventID: parent, Policy: contracts.PostingPolicyIndependent,
		Members: []orchestration.UFISPostingMember{makeMember("draft-a"), makeMember("draft-b")}}
	set, parentVersion, err := store.Ensure(ctx, item, set)
	if err != nil || parentVersion != 5 || len(set.Members) != 2 {
		t.Fatalf("Ensure() = %+v parentVersion=%d err=%v", set, parentVersion, err)
	}
	if set.Members[0].Command.IdempotencyKey == "" || set.Members[0].MappingID != "mapping-v1" || set.Members[0].RuleVersion != "1" {
		t.Fatalf("saved command/provenance did not reload: %+v", set.Members[0])
	}
	if _, err := pool.Exec(ctx, `UPDATE posting_set_members SET command_key='mutated-command' WHERE posting_set_id=$1 AND command_key='draft-a'`, setID); err == nil {
		t.Fatal("posting command identity must be immutable")
	}
	if _, err := store.Apply(ctx, item, orchestration.UFISPostingMutation{SetID: setID, ExpectedSetVersion: set.Version,
		CommandKey: "draft-a", MemberFrom: "PENDING", MemberTo: "SUBMITTED", SetTo: "SUBMITTING", ParentTo: contracts.StatusSubmitted}); !errors.Is(err, orchestration.ErrStaleLease) {
		t.Fatalf("stale parent version was accepted: %v", err)
	}
	var setVersion int64
	if err := pool.QueryRow(ctx, `SELECT version FROM posting_sets WHERE id=$1`, setID).Scan(&setVersion); err != nil || setVersion != set.Version {
		t.Fatalf("stale mutation changed posting set version to %d, err=%v", setVersion, err)
	}
	item.Version = parentVersion
	commit, err := store.Apply(ctx, item, orchestration.UFISPostingMutation{SetID: setID, ExpectedSetVersion: set.Version,
		CommandKey: "draft-a", MemberFrom: "PENDING", MemberTo: "SUBMITTED", SetTo: "SUBMITTING", ParentTo: contracts.StatusSubmitted})
	if err != nil {
		t.Fatal(err)
	}
	item.Status, item.Version = contracts.StatusSubmitted, commit.ParentVersion
	set.Version = commit.SetVersion
	first := uuid.NewString()
	commit, err = store.Apply(ctx, item, orchestration.UFISPostingMutation{SetID: setID, ExpectedSetVersion: set.Version,
		CommandKey: "draft-a", MemberFrom: "SUBMITTED", MemberTo: "POSTED", EngineEntryID: first, SetTo: "SUBMITTING",
		Attempt: &orchestration.UFISPostingAttempt{ID: uuid.New(), DerivedEventID: &childID, Operation: "SUBMIT", IdempotencyKey: "draft-a:submit:1", EngineEntryID: first, ResultStatus: "POSTED", OccurredAt: time.Now().UTC()}})
	if err != nil {
		t.Fatal(err)
	}
	item.Version, set.Version = commit.ParentVersion, commit.SetVersion
	commit, err = store.Apply(ctx, item, orchestration.UFISPostingMutation{SetID: setID, ExpectedSetVersion: set.Version,
		CommandKey: "draft-b", MemberFrom: "PENDING", MemberTo: "SUBMITTED", SetTo: "SUBMITTING"})
	if err != nil {
		t.Fatal(err)
	}
	item.Version, set.Version = commit.ParentVersion, commit.SetVersion
	commit, err = store.Apply(ctx, item, orchestration.UFISPostingMutation{SetID: setID, ExpectedSetVersion: set.Version,
		CommandKey: "draft-b", MemberFrom: "SUBMITTED", MemberTo: "POSTED", EngineEntryID: uuid.NewString(), SetTo: "SUBMITTING",
		Attempt: &orchestration.UFISPostingAttempt{ID: uuid.New(), DerivedEventID: &childID, Operation: "SUBMIT", IdempotencyKey: "draft-b:submit:1", ResultStatus: "POSTED", OccurredAt: time.Now().UTC()}})
	if err != nil {
		t.Fatal(err)
	}
	item.Version, set.Version = commit.ParentVersion, commit.SetVersion
	commit, err = store.Apply(ctx, item, orchestration.UFISPostingMutation{SetID: setID, ExpectedSetVersion: set.Version,
		SetTo: "POSTED", ReconcileParent: true})
	if err != nil || commit.ParentStatus != contracts.StatusPosted {
		t.Fatalf("atomic final reconciliation = %+v, %v", commit, err)
	}
	var parentStatus, derivedStatus string
	if err := pool.QueryRow(ctx, `SELECT status FROM inbox_events WHERE event_id=$1`, parent).Scan(&parentStatus); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT derived_status FROM derived_financial_events WHERE derived_event_id=$1`, childID).Scan(&derivedStatus); err != nil {
		t.Fatal(err)
	}
	var outboxCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM outbox_messages WHERE event_id=$1 AND idempotency_key=$2`, parent, parent+":POSTED").Scan(&outboxCount); err != nil {
		t.Fatal(err)
	}
	if parentStatus != "POSTED" || derivedStatus != "POSTED" || outboxCount != 1 {
		t.Fatalf("atomic final state parent=%s derived=%s outbox=%d", parentStatus, derivedStatus, outboxCount)
	}
}

func TestUFISPostingStoreAllowsMultipleGroupsPerParent(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	ctx := context.Background()
	parent := "evt-multiple-posting-groups-" + uuid.NewString()
	company := testutil.InsertUFISParentEvent(t, pool, parent, "PROCESSING")
	if _, err := pool.Exec(ctx, `UPDATE inbox_events SET version=3,fencing_token=4 WHERE event_id=$1`, parent); err != nil {
		t.Fatal(err)
	}
	release := testutil.InsertUFISKnowledgeRelease(t, pool)
	decisionA := testutil.InsertUFISDecision(t, pool, parent, release, "child-a", "MULTIPLE_DERIVATIONS", 2)
	decisionB := testutil.InsertUFISDecision(t, pool, parent, release, "child-b", "MULTIPLE_DERIVATIONS", 2)
	childA, _ := uuid.Parse(testutil.InsertDerivedEvent(t, pool, parent, company, release, decisionA, "child-a", 0))
	childB, _ := uuid.Parse(testutil.InsertDerivedEvent(t, pool, parent, company, release, decisionB, "child-b", 1))
	store, err := NewPostingSetStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	item := orchestration.WorkItem{Envelope: contracts.EventEnvelope{EventID: parent}, Status: contracts.StatusProcessing, Version: 3, FencingToken: 4}
	setA := orchestration.UFISPostingSet{ID: uuid.New(), ParentEventID: parent, Policy: contracts.PostingPolicyAtomic,
		Members: []orchestration.UFISPostingMember{{DerivedEventID: childA, CommandKey: "atomic-a"}, {DerivedEventID: childA, CommandKey: "atomic-b"}}}
	loadedA, version, err := store.Ensure(ctx, item, setA)
	if err != nil || len(loadedA.Members) != 2 {
		t.Fatalf("first group Ensure() = %+v, %v", loadedA, err)
	}
	item.Version = version
	setB := orchestration.UFISPostingSet{ID: uuid.New(), ParentEventID: parent, Policy: contracts.PostingPolicyIndependent,
		Members: []orchestration.UFISPostingMember{{DerivedEventID: childB, CommandKey: "independent-b"}}}
	if _, _, err := store.Ensure(ctx, item, setB); err != nil {
		t.Fatalf("second group Ensure() = %v", err)
	}
	sets, err := store.GetByParent(ctx, parent)
	if err != nil || len(sets) != 2 {
		t.Fatalf("GetByParent() returned %d groups, %v", len(sets), err)
	}
}
