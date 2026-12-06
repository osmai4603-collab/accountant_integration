package integration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/orchestration"
	ingestionpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/ingestion"
	"github.com/osmai4603-collab/accountant_integration/internal/reliability"
	"github.com/osmai4603-collab/accountant_integration/tests/testsupport"
)

const (
	p15SoakNotificationURL = "https://soak.invalid/notifications"
	p15SoakAcceptFloor     = 10000
)

// soakOutboxSink is an in-process outbox receiver. It signs and publishes
// without network I/O so the soak measures the relay, database, and worker
// path rather than an external webhook.
type soakOutboxSink struct {
	delivered atomic.Int64
}

func (s *soakOutboxSink) Sign(payload []byte) (string, error) {
	sum := sha256.Sum256(payload)
	return "sha256=" + hex.EncodeToString(sum[:]), nil
}

func (s *soakOutboxSink) Publish(_ context.Context, destination string, payload []byte, idempotencyKey, signature string) error {
	if destination != p15SoakNotificationURL {
		return fmt.Errorf("unexpected outbox destination %q", destination)
	}
	if len(payload) == 0 || idempotencyKey == "" || signature == "" {
		return fmt.Errorf("incomplete outbox message: payload_bytes=%d idempotency_key=%q signature=%q",
			len(payload), idempotencyKey, signature)
	}
	s.delivered.Add(1)
	return nil
}

// TestP15SoakOutboxMultiWorker runs an opt-in, long-running soak that
// exercises multiple worker replicas and a continuous outbox drain against a
// production-like PostgreSQL instance. It is skipped unless P15_SOAK_EVENTS is
// set. The full P15 acceptance run uses at least 10000 events.
func TestP15SoakOutboxMultiWorker(t *testing.T) {
	rawCount := os.Getenv("P15_SOAK_EVENTS")
	if rawCount == "" {
		t.Skip("set P15_SOAK_EVENTS (>=10000 for the P15 acceptance soak) to run the multi-worker outbox soak")
	}
	count, err := strconv.Atoi(rawCount)
	if err != nil || count < 1 || count > 100000 {
		t.Fatalf("P15_SOAK_EVENTS must be an integer from 1 to 100000, got %q", rawCount)
	}
	if count < p15SoakAcceptFloor && os.Getenv("P15_SOAK_ALLOW_SMALL") != "1" {
		t.Fatalf("P15_SOAK_EVENTS=%d is below the P15 acceptance floor of %d; set P15_SOAK_ALLOW_SMALL=1 only for a quick smoke run",
			count, p15SoakAcceptFloor)
	}
	workerCount := p15EnvInt(t, "P15_SOAK_WORKERS", 4, 1, 32)
	drainerCount := p15EnvInt(t, "P15_SOAK_OUTBOX_DRAINERS", 2, 1, 16)
	maxGoroutineGrowth := p15EnvInt(t, "P15_SOAK_MAX_GOROUTINE_GROWTH", 128, 0, 100000)
	maxHeapGrowthMB := p15EnvInt(t, "P15_SOAK_MAX_HEAP_GROWTH_MB", 512, 0, 100000)

	fixture := testsupport.NewSaleFixture(t)
	runtimeEnv := fixture.NewRuntime(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Minute)
	defer cancel()

	// Terminal notifications are only enqueued for connected systems that
	// expose a destination, so configure one before processing starts.
	if _, err := fixture.Integration.Exec(ctx, `
		UPDATE connected_systems SET notification_url=$1
		WHERE tenant_id=$2 AND company_id=$3 AND source_system=$4`,
		p15SoakNotificationURL, fixture.TenantID, fixture.CompanyID, fixture.SourceSystem); err != nil {
		t.Fatalf("configure terminal notification outbox: %v", err)
	}

	eventIDs := make([]string, 0, count)
	acceptStarted := time.Now()
	for i := 0; i < count; i++ {
		key := fmt.Sprintf("p15-soak-%d-%s", i, uuid.NewString())
		body := fixture.NewSaleBody(t, key, key, "1.00", fixture.CompanyID)
		accepted, err := fixture.AcceptSale(ctx, body, key)
		if err != nil {
			t.Fatalf("accept event %d: %v", i, err)
		}
		eventIDs = append(eventIDs, accepted.EventID)
	}
	acceptDuration := time.Since(acceptStarted)

	outboxStore, err := ingestionpostgres.NewOutboxStore(fixture.Integration)
	if err != nil {
		t.Fatal(err)
	}
	sink := &soakOutboxSink{}
	policy := reliability.DefaultRetryPolicy()

	processors := make([]*orchestration.Processor, 0, workerCount)
	for worker := 0; worker < workerCount; worker++ {
		processor, err := orchestration.NewProcessor(
			runtimeEnv.Lifecycle, runtimeEnv.Normalizer, runtimeEnv.Validator, runtimeEnv.Identity,
			runtimeEnv.Router, runtimeEnv.Mapper, runtimeEnv.Gateway,
			orchestration.ProcessorOptions{
				WorkerID: fmt.Sprintf("p15-soak-worker-%d-%s", worker, uuid.NewString()[:8]),
			},
		)
		if err != nil {
			t.Fatal(err)
		}
		processors = append(processors, processor)
	}

	baselineGoroutines, baselineHeap := p15RuntimeSnapshot()
	var peakGoroutines atomic.Int64
	var peakHeap atomic.Uint64
	stopSampler := make(chan struct{})
	samplerDone := make(chan struct{})
	go func() {
		defer close(samplerDone)
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stopSampler:
				return
			case <-ticker.C:
				var stats runtime.MemStats
				runtime.ReadMemStats(&stats)
				goroutines := int64(runtime.NumGoroutine())
				if goroutines > peakGoroutines.Load() {
					peakGoroutines.Store(goroutines)
				}
				if stats.HeapAlloc > peakHeap.Load() {
					peakHeap.Store(stats.HeapAlloc)
				}
			}
		}
	}()

	runErrors := make(chan error, workerCount+drainerCount+1)
	workersDone := make(chan struct{})

	var workers sync.WaitGroup
	processStarted := time.Now()
	for _, processor := range processors {
		workers.Add(1)
		go func(processor *orchestration.Processor) {
			defer workers.Done()
			for {
				if ctx.Err() != nil {
					runErrors <- ctx.Err()
					return
				}
				worked, err := processor.ProcessOne(ctx)
				if err != nil {
					runErrors <- fmt.Errorf("worker processing: %w", err)
					return
				}
				if worked {
					continue
				}
				unfinished, err := p15UnfinishedEvents(ctx, fixture, fixture.TenantID)
				if err != nil {
					runErrors <- fmt.Errorf("count unfinished events: %w", err)
					return
				}
				if unfinished == 0 {
					return
				}
				select {
				case <-time.After(10 * time.Millisecond):
				case <-ctx.Done():
					runErrors <- ctx.Err()
					return
				}
			}
		}(processor)
	}

	var drainers sync.WaitGroup
	for drainer := 0; drainer < drainerCount; drainer++ {
		relay, err := reliability.NewOutboxRelay(outboxStore, sink, sink, policy,
			fmt.Sprintf("p15-soak-drainer-%d-%s", drainer, uuid.NewString()[:8]), 30*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		drainers.Add(1)
		go func(relay *reliability.OutboxRelay) {
			defer drainers.Done()
			for {
				if ctx.Err() != nil {
					return
				}
				worked, err := relay.ProcessOne(ctx)
				if err != nil {
					runErrors <- fmt.Errorf("outbox drainer: %w", err)
					return
				}
				if worked {
					continue
				}
				select {
				case <-workersDone:
					// Workers close their transactions before returning, so a
					// final claim after quiescence covers the last commits.
					worked, err = relay.ProcessOne(ctx)
					if err != nil {
						runErrors <- fmt.Errorf("outbox final drain: %w", err)
						return
					}
					if !worked {
						return
					}
				case <-time.After(5 * time.Millisecond):
				case <-ctx.Done():
					return
				}
			}
		}(relay)
	}

	go func() {
		workers.Wait()
		close(workersDone)
	}()
	drainers.Wait()
	workers.Wait()
	processDuration := time.Since(processStarted)

	close(stopSampler)
	<-samplerDone
	close(runErrors)
	for err := range runErrors {
		t.Errorf("soak run: %v", err)
	}

	// Guarantee that no immediately deliverable message is left behind even if
	// a drainer raced with the final worker commit.
	finalRelay, err := reliability.NewOutboxRelay(outboxStore, sink, sink, policy,
		"p15-soak-final-drainer-"+uuid.NewString()[:8], 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	finalDrainStarted := time.Now()
	finalDrainCount := 0
	for {
		worked, err := finalRelay.ProcessOne(ctx)
		if err != nil {
			t.Fatalf("final outbox drain: %v", err)
		}
		if !worked {
			break
		}
		finalDrainCount++
	}
	finalDrainDuration := time.Since(finalDrainStarted)

	p15WaitForGoroutines(2 * time.Second)
	runtime.GC()
	runtime.GC()
	finalGoroutines, finalHeap := p15RuntimeSnapshot()
	goroutineGrowth := finalGoroutines - baselineGoroutines
	heapGrowthMB := float64(finalHeap)/1024/1024 - float64(baselineHeap)/1024/1024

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
	var outboxTotal, outboxDelivered, outboxOpen int
	if err := fixture.Integration.QueryRow(ctx, `
		SELECT count(*),
		       count(*) FILTER (WHERE status='DELIVERED'),
		       count(*) FILTER (WHERE status IN ('PENDING','PROCESSING','RETRY_WAIT'))
		FROM outbox_messages WHERE event_id=ANY($1)`, eventIDs).
		Scan(&outboxTotal, &outboxDelivered, &outboxOpen); err != nil {
		t.Fatal(err)
	}
	var deadLetters int
	if err := fixture.Integration.QueryRow(ctx, `
		SELECT count(*) FROM dead_letter_events WHERE event_id=ANY($1)`, eventIDs).
		Scan(&deadLetters); err != nil {
		t.Fatal(err)
	}

	acceptRate := float64(count) / acceptDuration.Seconds()
	processRate := float64(count) / processDuration.Seconds()

	if posted != count {
		t.Errorf("posted events = %d, want %d", posted, count)
	}
	if submissions != count || uniqueEntries != count {
		t.Errorf("engine submissions=%d unique entries=%d, want exactly %d each", submissions, uniqueEntries, count)
	}
	if outboxTotal != count {
		t.Errorf("outbox messages total = %d, want one terminal notification per accepted event (%d)", outboxTotal, count)
	}
	if outboxDelivered != count {
		t.Errorf("outbox delivered = %d of %d; expected 100%% delivery", outboxDelivered, count)
	}
	if outboxOpen != 0 {
		t.Errorf("outbox open messages = %d, want 0 after the soak", outboxOpen)
	}
	if sink.delivered.Load() != int64(count) {
		t.Errorf("publisher delivered = %d, want %d", sink.delivered.Load(), count)
	}
	if deadLetters != 0 {
		t.Errorf("dead-letter events = %d, want 0 for the success-path soak", deadLetters)
	}
	if goroutineGrowth > maxGoroutineGrowth {
		t.Errorf("goroutine growth after soak = %d (baseline %d, final %d), limit %d; possible resource leak",
			goroutineGrowth, baselineGoroutines, finalGoroutines, maxGoroutineGrowth)
	}
	if heapGrowthMB > float64(maxHeapGrowthMB) {
		t.Errorf("retained heap growth after soak = %.1f MiB, limit %d MiB; possible resource leak",
			heapGrowthMB, maxHeapGrowthMB)
	}

	t.Logf("P15 soak summary: events=%d workers=%d outbox_drainers=%d", count, workerCount, drainerCount)
	t.Logf("ingest: %s (%.1f events/sec); process: %s (%.1f events/sec)",
		acceptDuration.Round(time.Millisecond), acceptRate,
		processDuration.Round(time.Millisecond), processRate)
	t.Logf("outbox: total=%d delivered=%d open=%d final_drain=%d in %s; publisher_delivered=%d",
		outboxTotal, outboxDelivered, outboxOpen, finalDrainCount, finalDrainDuration.Round(time.Millisecond), sink.delivered.Load())
	t.Logf("integrity: posted=%d submissions=%d unique_entries=%d dead_letters=%d",
		posted, submissions, uniqueEntries, deadLetters)
	t.Logf("resources: goroutines baseline=%d peak=%d final=%d growth=%d; heap baseline=%.1f MiB peak=%.1f MiB final=%.1f MiB growth=%.1f MiB",
		baselineGoroutines, peakGoroutines.Load(), finalGoroutines, goroutineGrowth,
		float64(baselineHeap)/1024/1024, float64(peakHeap.Load())/1024/1024,
		float64(finalHeap)/1024/1024, heapGrowthMB)
}

func p15EnvInt(t *testing.T, name string, fallback, minimum, maximum int) int {
	t.Helper()
	raw := os.Getenv(name)
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < minimum || value > maximum {
		t.Fatalf("%s must be an integer from %d to %d, got %q", name, minimum, maximum, raw)
	}
	return value
}

func p15UnfinishedEvents(ctx context.Context, fixture *testsupport.SaleFixture, tenantID string) (int, error) {
	var unfinished int
	err := fixture.Integration.QueryRow(ctx, `
		SELECT count(*) FROM inbox_events
		WHERE tenant_id=$1
		  AND status NOT IN ('POSTED','NO_FINANCIAL_IMPACT','TERMINAL_FAILED','ENGINE_REJECTED','REJECTED')`,
		tenantID).Scan(&unfinished)
	return unfinished, err
}

func p15RuntimeSnapshot() (int, uint64) {
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return runtime.NumGoroutine(), stats.HeapAlloc
}

func p15WaitForGoroutines(limit time.Duration) {
	deadline := time.Now().Add(limit)
	previous := runtime.NumGoroutine()
	stable := 0
	for time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
		current := runtime.NumGoroutine()
		if current == previous {
			stable++
			if stable >= 2 {
				return
			}
		} else {
			stable = 0
			previous = current
		}
	}
}
