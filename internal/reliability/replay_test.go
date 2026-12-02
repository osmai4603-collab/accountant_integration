package reliability

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/gateway"
)

type fakeReplayStore struct {
	target ReplayTarget
	loaded bool
	posted bool
	queued bool
	rotate bool
	order  *[]string
}

func (s *fakeReplayStore) LoadReplayTarget(context.Context, string, uuid.UUID, string) (ReplayTarget, error) {
	s.loaded = true
	if s.order != nil {
		*s.order = append(*s.order, "load")
	}
	return s.target, nil
}
func (s *fakeReplayStore) MarkReplayPosted(context.Context, ReplayTarget, gateway.EngineResult) error {
	s.posted = true
	if s.order != nil {
		*s.order = append(*s.order, "posted")
	}
	return nil
}
func (s *fakeReplayStore) QueueReplay(_ context.Context, _ ReplayTarget, rotate bool) error {
	s.queued = true
	s.rotate = rotate
	if s.order != nil {
		*s.order = append(*s.order, "queued")
	}
	return nil
}

type fakeStatusReader struct {
	result gateway.EngineResult
	err    error
	order  *[]string
}

func (r fakeStatusReader) GetStatus(context.Context, uuid.UUID, string, string) (gateway.EngineResult, error) {
	if r.order != nil {
		*r.order = append(*r.order, "status")
	}
	return r.result, r.err
}

func TestReplayChecksEngineBeforeChangingState(t *testing.T) {
	order := []string{}
	target := ReplayTarget{EventID: "e-1", TenantID: "tenant-a", CompanyID: uuid.New(), SourceSystem: "pos", IdempotencyKey: "key", Status: contracts.StatusTerminalFailed, Version: 3, FencingToken: 1}
	store := &fakeReplayStore{target: target, order: &order}
	service, _ := NewReplayService(store, fakeStatusReader{result: gateway.EngineResult{Status: gateway.StatusPosted, EntryID: uuid.NewString()}, order: &order})
	if err := service.Replay(context.Background(), target.TenantID, target.CompanyID, target.EventID); err != nil {
		t.Fatal(err)
	}
	if len(order) != 3 || order[0] != "load" || order[1] != "status" || order[2] != "posted" || !store.posted || store.queued {
		t.Fatalf("replay order=%v posted=%v queued=%v", order, store.posted, store.queued)
	}
}

func TestReplayQueuesOnlyAfterConfirmedFailureOrNoRecord(t *testing.T) {
	target := ReplayTarget{EventID: "e-2", TenantID: "tenant-a", CompanyID: uuid.New(), SourceSystem: "pos", IdempotencyKey: "key", Status: contracts.StatusTerminalFailed, Version: 2, FencingToken: 1}
	for _, test := range []struct {
		name   string
		result gateway.EngineResult
		err    error
	}{
		{name: "no engine record", err: gateway.ErrStatusNotFound},
		{name: "retryable failure confirmed", result: gateway.EngineResult{Status: gateway.StatusRetryableFailure}},
		{name: "permanent failure needs new key", result: gateway.EngineResult{Status: gateway.StatusEngineRejected}},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &fakeReplayStore{target: target}
			service, _ := NewReplayService(store, fakeStatusReader{result: test.result, err: test.err})
			if err := service.Replay(context.Background(), target.TenantID, target.CompanyID, target.EventID); err != nil {
				t.Fatal(err)
			}
			if !store.queued || store.posted {
				t.Fatalf("replay queued=%v posted=%v", store.queued, store.posted)
			}
			wantRotate := test.result.Status == gateway.StatusEngineRejected
			if store.rotate != wantRotate {
				t.Fatalf("replay key rotation=%v, want %v", store.rotate, wantRotate)
			}
		})
	}
}

func TestReplayRefusesUnknownOrInProgressEngineStatus(t *testing.T) {
	target := ReplayTarget{EventID: "e-3", TenantID: "tenant-a", CompanyID: uuid.New(), SourceSystem: "pos", IdempotencyKey: "key", Status: contracts.StatusReconciliationRequired, Version: 4, FencingToken: 2}
	for _, status := range []gateway.SubmissionStatus{gateway.StatusInProgress, "UNKNOWN"} {
		store := &fakeReplayStore{target: target}
		service, _ := NewReplayService(store, fakeStatusReader{result: gateway.EngineResult{Status: status}})
		err := service.Replay(context.Background(), target.TenantID, target.CompanyID, target.EventID)
		if err == nil || store.queued || store.posted {
			t.Fatalf("status %q replay err=%v queued=%v posted=%v", status, err, store.queued, store.posted)
		}
	}
	store := &fakeReplayStore{target: target}
	service, _ := NewReplayService(store, fakeStatusReader{err: errors.New("status database unavailable")})
	if err := service.Replay(context.Background(), target.TenantID, target.CompanyID, target.EventID); err == nil || store.queued || store.posted {
		t.Fatalf("status lookup failure replay err=%v queued=%v posted=%v", err, store.queued, store.posted)
	}
}
