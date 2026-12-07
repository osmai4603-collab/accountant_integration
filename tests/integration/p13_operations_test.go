package integration

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
	"github.com/osmai4603-collab/accountant_integration/internal/orchestration"
	"github.com/osmai4603-collab/accountant_integration/internal/reliability"
	"github.com/osmai4603-collab/accountant_integration/internal/tracecontext"
	"github.com/osmai4603-collab/accountant_integration/tests/testsupport"
)

type recoverableEngine struct {
	port.EngineGateway
	failed      bool
	traceparent string
}

func (g *recoverableEngine) Submit(ctx context.Context, command port.EngineCommand) (port.EngineResult, error) {
	g.traceparent = tracecontext.FromContext(ctx)
	if !g.failed {
		g.failed = true
		return port.EngineResult{
			Status: port.StatusRetryableFailure, FailureCode: "ENGINE_UNAVAILABLE",
			FailureClass: "transient", Message: "injected engine outage",
		}, nil
	}
	return g.EngineGateway.Submit(ctx, command)
}

func TestP13ExpiredLeaseRejectsLateFencedTransition(t *testing.T) {
	fixture := testsupport.NewSaleFixture(t)
	runtime := fixture.NewRuntime(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	key := "p13-fence-" + uuid.NewString()
	body := fixture.NewSaleBody(t, key, key, "12.00", fixture.CompanyID)
	accepted, err := fixture.AcceptSale(ctx, body, key)
	if err != nil {
		t.Fatal(err)
	}

	first, ok, err := runtime.Lifecycle.ClaimNext(ctx, "p13-slow-worker", 10*time.Second, orchestration.ClaimPolicy{AllowUFISResumeWhenPostedSetExists: true})
	if err != nil || !ok {
		t.Fatalf("first claim worked=%v err=%v", ok, err)
	}
	if _, err := fixture.Integration.Exec(ctx,
		`UPDATE inbox_events SET lease_until=NOW()-INTERVAL '1 second' WHERE event_id=$1`,
		accepted.EventID); err != nil {
		t.Fatal(err)
	}
	second, ok, err := runtime.Lifecycle.ClaimNext(ctx, "p13-recovery-worker", time.Minute, orchestration.ClaimPolicy{AllowUFISResumeWhenPostedSetExists: true})
	if err != nil || !ok {
		t.Fatalf("recovery claim worked=%v err=%v", ok, err)
	}
	if second.FencingToken <= first.FencingToken {
		t.Fatalf("recovery fencing token=%d, first token=%d", second.FencingToken, first.FencingToken)
	}

	_, err = runtime.Lifecycle.Transition(ctx, orchestration.EventTransition{
		EventID: accepted.EventID, From: contracts.StatusProcessing, To: contracts.StatusSubmitted,
		ExpectedVersion: first.Version, FencingToken: first.FencingToken, AttemptCount: first.AttemptCount,
	})
	if !errors.Is(err, orchestration.ErrStaleLease) {
		t.Fatalf("late stale transition error = %v, want ErrStaleLease", err)
	}
	var status string
	var fencingToken int64
	if err := fixture.Integration.QueryRow(ctx,
		`SELECT status,fencing_token FROM inbox_events WHERE event_id=$1`, accepted.EventID).
		Scan(&status, &fencingToken); err != nil {
		t.Fatal(err)
	}
	if status != string(contracts.StatusProcessing) || fencingToken != second.FencingToken {
		t.Fatalf("event status=%s fence=%d; want PROCESSING fence=%d", status, fencingToken, second.FencingToken)
	}
}

func TestP13EngineRecoveryPostsOnceAfterTransientOutage(t *testing.T) {
	fixture := testsupport.NewSaleFixture(t)
	runtime := fixture.NewRuntime(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	key := "p13-recovery-" + uuid.NewString()
	body := fixture.NewSaleBody(t, key, key, "18.00", fixture.CompanyID)
	accepted, err := fixture.AcceptSaleWithTraceparent(ctx, body, key,
		"00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	if err != nil {
		t.Fatal(err)
	}
	engine := &recoverableEngine{EngineGateway: runtime.Gateway}
	processor, err := orchestration.NewProcessor(
		runtime.Lifecycle, runtime.Normalizer, runtime.Validator, runtime.Identity,
		runtime.Router, runtime.Mapper, engine,
		orchestration.ProcessorOptions{
			WorkerID: "p13-recovery-worker",
			RetryPolicy: reliability.RetryPolicy{
				BaseDelay: time.Millisecond, MaxDelay: time.Millisecond, MaxAttempts: 3,
				RandomInt63n: func(int64) int64 { return 0 },
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		worked, err := processor.ProcessOne(ctx)
		if err != nil || !worked {
			t.Fatalf("attempt %d worked=%v err=%v", attempt+1, worked, err)
		}
	}
	var status string
	if err := fixture.Integration.QueryRow(ctx,
		`SELECT status FROM inbox_events WHERE event_id=$1`, accepted.EventID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != string(contracts.StatusPosted) {
		t.Fatalf("recovered event status = %s, want POSTED", status)
	}
	if engine.traceparent != "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01" {
		t.Fatalf("engine traceparent = %q; trace context was not propagated", engine.traceparent)
	}
	var submissionCount, distinctEntryCount int
	if err := fixture.Integration.QueryRow(ctx, `
		SELECT count(*), count(DISTINCT engine_entry_id)
		FROM engine_submissions
		WHERE event_id=$1 AND engine_entry_id IS NOT NULL`, accepted.EventID).
		Scan(&submissionCount, &distinctEntryCount); err != nil {
		t.Fatal(err)
	}
	if submissionCount != 1 || distinctEntryCount != 1 {
		t.Fatalf("engine submissions=%d distinct entries=%d; want exactly one posted entry", submissionCount, distinctEntryCount)
	}
}

func TestP13SoakPostingPath(t *testing.T) {
	rawCount := os.Getenv("P13_SOAK_EVENTS")
	if rawCount == "" {
		t.Skip("set P13_SOAK_EVENTS to run the opt-in PostgreSQL posting soak")
	}
	count, err := strconv.Atoi(rawCount)
	if err != nil || count < 1 || count > 10000 {
		t.Fatalf("P13_SOAK_EVENTS must be an integer from 1 to 10000, got %q", rawCount)
	}

	fixture := testsupport.NewSaleFixture(t)
	runtime := fixture.NewRuntime(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	eventIDs := make([]string, 0, count)
	started := time.Now()
	for i := 0; i < count; i++ {
		key := fmt.Sprintf("p13-soak-%d-%s", i, uuid.NewString())
		body := fixture.NewSaleBody(t, key, key, "1.00", fixture.CompanyID)
		accepted, err := fixture.AcceptSale(ctx, body, key)
		if err != nil {
			t.Fatalf("accept event %d: %v", i, err)
		}
		eventIDs = append(eventIDs, accepted.EventID)
	}
	const workerCount = 4
	errorsByWorker := make(chan error, workerCount)
	var workers sync.WaitGroup
	for worker := 0; worker < workerCount; worker++ {
		processor, err := orchestration.NewProcessor(
			runtime.Lifecycle, runtime.Normalizer, runtime.Validator, runtime.Identity,
			runtime.Router, runtime.Mapper, runtime.Gateway,
			orchestration.ProcessorOptions{WorkerID: fmt.Sprintf("p13-soak-worker-%d", worker)},
		)
		if err != nil {
			t.Fatal(err)
		}
		workers.Add(1)
		go func(processor *orchestration.Processor) {
			defer workers.Done()
			for {
				worked, err := processor.ProcessOne(ctx)
				if err != nil {
					errorsByWorker <- err
					return
				}
				if !worked {
					return
				}
			}
		}(processor)
	}
	workers.Wait()
	close(errorsByWorker)
	for err := range errorsByWorker {
		t.Errorf("soak worker: %v", err)
	}
	var posted, submissions, uniqueEntries int
	if err := fixture.Integration.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE status='POSTED')
		FROM inbox_events WHERE event_id=ANY($1)`, eventIDs).Scan(&posted); err != nil {
		t.Fatal(err)
	}
	if err := fixture.Integration.QueryRow(ctx, `
		SELECT count(*), count(DISTINCT engine_entry_id)
		FROM engine_submissions
		WHERE event_id=ANY($1) AND engine_entry_id IS NOT NULL`, eventIDs).
		Scan(&submissions, &uniqueEntries); err != nil {
		t.Fatal(err)
	}
	if posted != count || submissions != count || uniqueEntries != count {
		t.Fatalf("soak results posted=%d submissions=%d unique entries=%d, want %d", posted, submissions, uniqueEntries, count)
	}
	t.Logf("posted %d events without duplicate engine entries in %s", count, time.Since(started))
}
