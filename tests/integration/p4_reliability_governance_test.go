package integration

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
	"github.com/osmai4603-collab/accountant_integration/internal/orchestration"
	"github.com/osmai4603-collab/accountant_integration/internal/outboxhttp"
	adminpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/admin"
	ingestionpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/ingestion"
	reconciliationpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/reconciliation"
	securitypostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/security"
	"github.com/osmai4603-collab/accountant_integration/internal/reconciliation"
	"github.com/osmai4603-collab/accountant_integration/internal/reliability"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
	"github.com/osmai4603-collab/accountant_integration/internal/validation"
	"github.com/osmai4603-collab/accountant_integration/tests/testsupport"
	"github.com/shopspring/decimal"
)

type retryableFailureGateway struct{ calls int }

func (g *retryableFailureGateway) Submit(context.Context, port.EngineCommand) (port.EngineResult, error) {
	g.calls++
	return port.EngineResult{Status: port.StatusRetryableFailure, FailureCode: "ENGINE_TEMPORARY", FailureClass: "transient", Message: "temporary outage"}, nil
}
func (g *retryableFailureGateway) GetStatus(context.Context, uuid.UUID, string, string) (port.EngineResult, error) {
	return port.EngineResult{Status: port.StatusRetryableFailure, FailureCode: "ENGINE_TEMPORARY", FailureClass: "transient"}, nil
}
func (*retryableFailureGateway) HealthCheck(context.Context) error { return nil }

type rejectedGateway struct{ calls int }

func (g *rejectedGateway) Submit(context.Context, port.EngineCommand) (port.EngineResult, error) {
	g.calls++
	return port.EngineResult{Status: port.StatusEngineRejected, FailureCode: "PERIOD_CLOSED", FailureClass: "accounting", Message: "period closed"}, nil
}
func (*rejectedGateway) GetStatus(context.Context, uuid.UUID, string, string) (port.EngineResult, error) {
	return port.EngineResult{Status: port.StatusEngineRejected, FailureCode: "PERIOD_CLOSED"}, nil
}
func (*rejectedGateway) HealthCheck(context.Context) error { return nil }

type fixedStatusReader struct {
	result port.EngineResult
	err    error
	calls  int
}

func (r *fixedStatusReader) GetStatus(context.Context, uuid.UUID, string, string) (port.EngineResult, error) {
	r.calls++
	return r.result, r.err
}

type toggleOutboxPublisher struct {
	calls int
}

func (p *toggleOutboxPublisher) Publish(context.Context, string, []byte, string, string) error {
	p.calls++
	if p.calls == 1 {
		return errors.New("temporary network failure")
	}
	return nil
}

type invalidSaleValidator struct{}

func (invalidSaleValidator) Validate(context.Context, contracts.EconomicEvent) validation.ValidationReport {
	return validation.ValidationReport{Issues: []validation.ValidationIssue{{Code: "VALIDATION_FAILED"}}, Detail: "sale totals are invalid"}
}

func TestP4RetryExhaustionWritesCompleteDLQAndTransactionalOutbox(t *testing.T) {
	fixture := testsupport.NewSaleFixture(t)
	runtime := fixture.NewRuntime(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	idempotencyKey := "p4-retry-key-" + uuid.NewString()
	body := fixture.NewSaleBody(t, idempotencyKey, "p4-retry-source-"+uuid.NewString(), "123.45", fixture.CompanyID)
	accepted, err := fixture.AcceptSale(ctx, body, idempotencyKey)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.Integration.Exec(ctx, `UPDATE connected_systems SET notification_url='https://receiver.invalid/notify' WHERE tenant_id=$1 AND company_id=$2 AND source_system=$3`, fixture.TenantID, fixture.CompanyID, fixture.SourceSystem); err != nil {
		t.Fatal(err)
	}
	engine := &retryableFailureGateway{}
	processor := newP4Processor(t, runtime, engine, runtime.Validator, reliability.RetryPolicy{
		BaseDelay: time.Second, MaxDelay: time.Second, MaxAttempts: 2, RandomInt63n: func(int64) int64 { return 0 },
	})
	if worked, err := processor.ProcessOne(ctx); err != nil || !worked {
		t.Fatalf("first retry attempt worked=%v err=%v", worked, err)
	}
	if worked, err := processor.ProcessOne(ctx); err != nil || !worked {
		t.Fatalf("second retry attempt worked=%v err=%v", worked, err)
	}
	if engine.calls != 2 {
		t.Fatalf("engine Submit calls=%d, want 2", engine.calls)
	}
	var status string
	var totalAttempts, retryAttempts int
	if err := fixture.Integration.QueryRow(ctx, `SELECT status, attempt_count, retry_attempt FROM inbox_events WHERE event_id=$1`, accepted.EventID).Scan(&status, &totalAttempts, &retryAttempts); err != nil {
		t.Fatal(err)
	}
	if status != string(contracts.StatusTerminalFailed) || totalAttempts != 2 || retryAttempts != 1 {
		t.Fatalf("terminal event status=%s attempts=%d retry_attempts=%d", status, totalAttempts, retryAttempts)
	}
	var dlqCount, historyCount, outboxCount int
	if err := fixture.Integration.QueryRow(ctx, `
		SELECT count(*), COALESCE(max(jsonb_array_length(attempt_history)),0)
		FROM dead_letter_events WHERE event_id=$1 AND failure_code='RETRY_ATTEMPTS_EXHAUSTED'`, accepted.EventID).Scan(&dlqCount, &historyCount); err != nil {
		t.Fatal(err)
	}
	if err := fixture.Integration.QueryRow(ctx, `SELECT count(*) FROM outbox_messages WHERE event_id=$1 AND status='PENDING'`, accepted.EventID).Scan(&outboxCount); err != nil {
		t.Fatal(err)
	}
	if dlqCount != 1 || historyCount < 2 || outboxCount != 1 {
		t.Fatalf("DLQ count=%d attempt history=%d outbox count=%d", dlqCount, historyCount, outboxCount)
	}
	if _, err := fixture.Integration.Exec(ctx, `DELETE FROM dead_letter_events WHERE event_id=$1`, accepted.EventID); err == nil {
		t.Fatal("physical deletion of a dead-letter record succeeded")
	}
}

func TestP4OutboxFailureRollsBackTheLifecycleTransition(t *testing.T) {
	fixture := testsupport.NewSaleFixture(t)
	runtime := fixture.NewRuntime(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	idempotencyKey := "p4-atomic-key-" + uuid.NewString()
	body := fixture.NewSaleBody(t, idempotencyKey, "p4-atomic-source-"+uuid.NewString(), "23.00", fixture.CompanyID)
	accepted, err := fixture.AcceptSale(ctx, body, idempotencyKey)
	if err != nil {
		t.Fatal(err)
	}
	_, err = fixture.Integration.Exec(ctx, `UPDATE connected_systems SET notification_url='https://receiver.invalid/notify' WHERE tenant_id=$1 AND company_id=$2 AND source_system=$3`, fixture.TenantID, fixture.CompanyID, fixture.SourceSystem)
	if err != nil {
		t.Fatal(err)
	}
	_, err = fixture.Integration.Exec(ctx, `ALTER TABLE outbox_messages ADD CONSTRAINT test_outbox_failure CHECK (false)`)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = fixture.Integration.Exec(context.Background(), `ALTER TABLE outbox_messages DROP CONSTRAINT IF EXISTS test_outbox_failure`)
	})
	engine := &rejectedGateway{}
	processor := newP4Processor(t, runtime, engine, runtime.Validator, reliability.DefaultRetryPolicy())
	if worked, err := processor.ProcessOne(ctx); err == nil || !worked {
		t.Fatalf("terminal transition with forced outbox failure worked=%v err=%v", worked, err)
	}
	var status string
	if err := fixture.Integration.QueryRow(ctx, `SELECT status FROM inbox_events WHERE event_id=$1`, accepted.EventID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	var dlqCount, outboxCount int
	_ = fixture.Integration.QueryRow(ctx, `SELECT count(*) FROM dead_letter_events WHERE event_id=$1`, accepted.EventID).Scan(&dlqCount)
	_ = fixture.Integration.QueryRow(ctx, `SELECT count(*) FROM outbox_messages WHERE event_id=$1`, accepted.EventID).Scan(&outboxCount)
	if status != string(contracts.StatusSubmitted) || dlqCount != 0 || outboxCount != 0 {
		t.Fatalf("outbox failure left status=%s DLQ=%d outbox=%d; want submitted/0/0", status, dlqCount, outboxCount)
	}
}

func TestP4ValidationAndEngineRejectionNeverRetryAutomatically(t *testing.T) {
	t.Run("validation failure", func(t *testing.T) {
		fixture := testsupport.NewSaleFixture(t)
		runtime := fixture.NewRuntime(t)
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		idempotencyKey := "p4-invalid-key-" + uuid.NewString()
		body := fixture.NewSaleBody(t, idempotencyKey, "p4-invalid-source-"+uuid.NewString(), "10.00", fixture.CompanyID)
		accepted, err := fixture.AcceptSale(ctx, body, idempotencyKey)
		if err != nil {
			t.Fatal(err)
		}
		engine := &retryableFailureGateway{}
		processor := newP4Processor(t, runtime, engine, invalidSaleValidator{}, reliability.DefaultRetryPolicy())
		if worked, err := processor.ProcessOne(ctx); err != nil || !worked {
			t.Fatalf("invalid event worked=%v err=%v", worked, err)
		}
		if engine.calls != 0 {
			t.Fatalf("validation failure submitted to engine %d times", engine.calls)
		}
		assertLifecycleOutcome(t, ctx, fixture.Integration, accepted.EventID, string(contracts.StatusTerminalFailed), "VALIDATION_FAILED")
	})
	t.Run("engine rejection", func(t *testing.T) {
		fixture := testsupport.NewSaleFixture(t)
		runtime := fixture.NewRuntime(t)
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		idempotencyKey := "p4-rejected-key-" + uuid.NewString()
		body := fixture.NewSaleBody(t, idempotencyKey, "p4-rejected-source-"+uuid.NewString(), "10.00", fixture.CompanyID)
		accepted, err := fixture.AcceptSale(ctx, body, idempotencyKey)
		if err != nil {
			t.Fatal(err)
		}
		engine := &rejectedGateway{}
		processor := newP4Processor(t, runtime, engine, runtime.Validator, reliability.DefaultRetryPolicy())
		if worked, err := processor.ProcessOne(ctx); err != nil || !worked {
			t.Fatalf("rejected event worked=%v err=%v", worked, err)
		}
		if worked, err := processor.ProcessOne(ctx); err != nil || worked {
			t.Fatalf("engine rejection was automatically retried: worked=%v err=%v", worked, err)
		}
		if engine.calls != 1 {
			t.Fatalf("engine rejection Submit calls=%d, want 1", engine.calls)
		}
		assertLifecycleOutcome(t, ctx, fixture.Integration, accepted.EventID, string(contracts.StatusEngineRejected), "PERIOD_CLOSED")
	})
}

func TestP4ReplayChecksPostedStatusBeforeUpdatingLifecycle(t *testing.T) {
	fixture := testsupport.NewSaleFixture(t)
	runtime := fixture.NewRuntime(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	idempotencyKey := "p4-replay-key-" + uuid.NewString()
	body := fixture.NewSaleBody(t, idempotencyKey, "p4-replay-source-"+uuid.NewString(), "10.00", fixture.CompanyID)
	accepted, err := fixture.AcceptSale(ctx, body, idempotencyKey)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.Integration.Exec(ctx, `UPDATE connected_systems SET notification_url='https://receiver.invalid/notify' WHERE tenant_id=$1 AND company_id=$2 AND source_system=$3`, fixture.TenantID, fixture.CompanyID, fixture.SourceSystem); err != nil {
		t.Fatal(err)
	}
	rejected := &rejectedGateway{}
	processor := newP4Processor(t, runtime, rejected, runtime.Validator, reliability.DefaultRetryPolicy())
	if worked, err := processor.ProcessOne(ctx); err != nil || !worked {
		t.Fatalf("initial rejected processing worked=%v err=%v", worked, err)
	}
	var priorSubmissionCount int
	if err := fixture.Integration.QueryRow(ctx, `
		SELECT count(*) FROM engine_submissions WHERE event_id=$1 AND idempotency_key=$2`,
		accepted.EventID, idempotencyKey).Scan(&priorSubmissionCount); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.Integration.Exec(ctx, `
		INSERT INTO engine_submissions (id, event_id, idempotency_key, status, submitted_at, updated_at)
		VALUES ($1,$2,$3,'HISTORICAL',NOW()-INTERVAL '1 minute',NOW()-INTERVAL '1 minute')`,
		uuid.New(), accepted.EventID, idempotencyKey); err != nil {
		t.Fatal(err)
	}
	entryID := uuid.NewString()
	status := &fixedStatusReader{result: port.EngineResult{Status: port.StatusPosted, EntryID: entryID}}
	replayStore, err := adminpostgres.NewReplayStore(fixture.Integration)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := reliability.NewReplayService(replayStore, status)
	if err != nil {
		t.Fatal(err)
	}
	if err := replay.Replay(ctx, fixture.TenantID, fixture.CompanyID, accepted.EventID); err != nil {
		t.Fatal(err)
	}
	var lifecycleStatus string
	var storedEntryID uuid.UUID
	if err := fixture.Integration.QueryRow(ctx, `SELECT status FROM inbox_events WHERE event_id=$1`, accepted.EventID).Scan(&lifecycleStatus); err != nil {
		t.Fatal(err)
	}
	if err := fixture.Integration.QueryRow(ctx, `SELECT engine_entry_id FROM engine_submissions WHERE event_id=$1 ORDER BY updated_at DESC LIMIT 1`, accepted.EventID).Scan(&storedEntryID); err != nil {
		t.Fatal(err)
	}
	var submissionCount, historicalSubmissionCount int
	if err := fixture.Integration.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE status='HISTORICAL')
		FROM engine_submissions WHERE event_id=$1 AND idempotency_key=$2`,
		accepted.EventID, idempotencyKey).Scan(&submissionCount, &historicalSubmissionCount); err != nil {
		t.Fatal(err)
	}
	var postedNotification int
	if err := fixture.Integration.QueryRow(ctx, `SELECT count(*) FROM outbox_messages WHERE event_id=$1 AND idempotency_key=$2`, accepted.EventID, accepted.EventID+":POSTED").Scan(&postedNotification); err != nil {
		t.Fatal(err)
	}
	if status.calls != 1 || rejected.calls != 1 || lifecycleStatus != string(contracts.StatusPosted) ||
		storedEntryID.String() != entryID || postedNotification != 1 ||
		submissionCount != priorSubmissionCount+1 || historicalSubmissionCount != 1 {
		t.Fatalf("replay status calls=%d submit calls=%d lifecycle=%s entry=%s notifications=%d submissions=%d historical=%d",
			status.calls, rejected.calls, lifecycleStatus, storedEntryID, postedNotification, submissionCount, historicalSubmissionCount)
	}
}

func TestP4OutboxRelayPersistsRetryAndCompletesDelivery(t *testing.T) {
	fixture := testsupport.NewSaleFixture(t)
	runtime := fixture.NewRuntime(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	idempotencyKey := "p4-outbox-retry-key-" + uuid.NewString()
	body := fixture.NewSaleBody(t, idempotencyKey, "p4-outbox-retry-source-"+uuid.NewString(), "10.00", fixture.CompanyID)
	accepted, err := fixture.AcceptSale(ctx, body, idempotencyKey)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.Integration.Exec(ctx, `UPDATE connected_systems SET notification_url='https://receiver.invalid/notify' WHERE tenant_id=$1 AND company_id=$2 AND source_system=$3`, fixture.TenantID, fixture.CompanyID, fixture.SourceSystem); err != nil {
		t.Fatal(err)
	}
	processor := newP4Processor(t, runtime, &rejectedGateway{}, runtime.Validator, reliability.DefaultRetryPolicy())
	if worked, err := processor.ProcessOne(ctx); err != nil || !worked {
		t.Fatalf("terminal processing worked=%v err=%v", worked, err)
	}
	store, err := ingestionpostgres.NewOutboxStore(fixture.Integration)
	if err != nil {
		t.Fatal(err)
	}
	publisher := &toggleOutboxPublisher{}
	signer, err := outboxhttp.NewSigningPublisher([]byte("01234567890123456789012345678901"), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	policy := reliability.RetryPolicy{BaseDelay: time.Second, MaxDelay: time.Second, MaxAttempts: 3, RandomInt63n: func(int64) int64 { return 0 }}
	relay, err := reliability.NewOutboxRelay(store, publisher, signer, policy, "p4-outbox-test", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if worked, err := relay.ProcessOne(ctx); !worked || err == nil {
		t.Fatalf("first delivery attempt worked=%v err=%v; want persisted retry", worked, err)
	}
	var status, lastError string
	if err := fixture.Integration.QueryRow(ctx, `SELECT status,last_error_code FROM outbox_messages WHERE event_id=$1 AND idempotency_key=$2`, accepted.EventID, accepted.EventID+":ENGINE_REJECTED").Scan(&status, &lastError); err != nil {
		t.Fatal(err)
	}
	if status != "RETRY_WAIT" || lastError != "PUBLISH_FAILED" {
		t.Fatalf("failed delivery status=%s error=%s; want RETRY_WAIT/PUBLISH_FAILED", status, lastError)
	}
	if _, err := fixture.Integration.Exec(ctx, `UPDATE outbox_messages SET next_retry_at=NOW()-INTERVAL '1 second' WHERE event_id=$1 AND idempotency_key=$2`, accepted.EventID, accepted.EventID+":ENGINE_REJECTED"); err != nil {
		t.Fatal(err)
	}
	if worked, err := relay.ProcessOne(ctx); !worked || err != nil {
		t.Fatalf("second delivery attempt worked=%v err=%v", worked, err)
	}
	var signature string
	if err := fixture.Integration.QueryRow(ctx, `SELECT status,signature FROM outbox_messages WHERE event_id=$1 AND idempotency_key=$2`, accepted.EventID, accepted.EventID+":ENGINE_REJECTED").Scan(&status, &signature); err != nil {
		t.Fatal(err)
	}
	if status != "DELIVERED" || !strings.HasPrefix(signature, "sha256=") || publisher.calls != 2 {
		t.Fatalf("delivered state=%s signature=%q publish calls=%d", status, signature, publisher.calls)
	}
}

func TestP4ReconciliationPersistsRunAndRequiresEvidenceToResolve(t *testing.T) {
	fixture := testsupport.NewSaleFixture(t)
	runtime := fixture.NewRuntime(t)
	idempotencyKey := "p4-reconciliation-key-" + uuid.NewString()
	sourceRef := "p4-reconciliation-source-" + uuid.NewString()
	body := fixture.NewSaleBody(t, idempotencyKey, sourceRef, "13.75", fixture.CompanyID)
	accepted, err := fixture.AcceptSale(context.Background(), body, idempotencyKey)
	if err != nil {
		t.Fatal(err)
	}
	processor := runtime.NewProcessor(t, runtime.Gateway)
	if worked, err := processor.ProcessOne(context.Background()); err != nil || !worked {
		t.Fatalf("post reconciliation sample sale worked=%v err=%v", worked, err)
	}
	store, err := reconciliationpostgres.NewReconciliationStore(fixture.Integration)
	if err != nil {
		t.Fatal(err)
	}
	engine, err := reconciliation.NewEngine(store)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	run, err := engine.Run(context.Background(), reconciliation.RunRequest{
		TenantID: fixture.TenantID, CompanyID: fixture.CompanyID, SourceSystem: fixture.SourceSystem,
		LedgerID: fixture.LedgerID, PeriodStart: start, PeriodEnd: end, Currency: "SAR",
		Source: []reconciliation.SourceRecord{
			{SourceRef: sourceRef, Amount: decimalAmount("13.75"), Currency: "SAR", OccurredAt: fixture.EffectiveAt},
			{SourceRef: "source-missing-1", Amount: decimalAmount("12.00"), Currency: "SAR", OccurredAt: fixture.EffectiveAt},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Discrepancies) != 1 || run.Discrepancies[0].Type != reconciliation.DiscrepancyMissing {
		t.Fatalf("reconciliation result = %#v", run.Discrepancies)
	}
	if run.IntegrationCount != 1 || run.PostedCount != 1 || !run.IntegrationAmount.Equal(decimalAmount("13.75")) || !run.EngineAmount.Equal(decimalAmount("13.75")) {
		t.Fatalf("reconciliation amounts integration=%s engine=%s counts=%d/%d", run.IntegrationAmount, run.EngineAmount, run.IntegrationCount, run.PostedCount)
	}
	var engineAmount string
	if err := fixture.Integration.QueryRow(context.Background(), `SELECT amount::text FROM engine_submissions WHERE event_id=$1 AND status='POSTED'`, accepted.EventID).Scan(&engineAmount); err != nil {
		t.Fatal(err)
	}
	if !decimalAmount(engineAmount).Equal(decimalAmount("13.75")) {
		t.Fatalf("confirmed engine amount=%s, want 13.75 from posted journal", engineAmount)
	}
	var itemID uuid.UUID
	if err := fixture.Integration.QueryRow(context.Background(), `SELECT id FROM reconciliation_items WHERE run_id=$1 AND status='OPEN'`, run.ID).Scan(&itemID); err != nil {
		t.Fatal(err)
	}
	if err := store.ResolveDiscrepancy(context.Background(), fixture.TenantID, fixture.CompanyID, itemID, "", "reason", "evidence-1"); !errors.Is(err, reconciliation.ErrInvalidResolution) {
		t.Fatalf("resolution without actor = %v", err)
	}
	if err := store.ResolveDiscrepancy(context.Background(), fixture.TenantID, uuid.New(), itemID, "operator", "source checked", "manifest-2026-06"); !errors.Is(err, reconciliation.ErrDiscrepancyNotFound) {
		t.Fatalf("cross-company resolution = %v", err)
	}
	if err := store.ResolveDiscrepancy(context.Background(), fixture.TenantID, fixture.CompanyID, itemID, "operator-1", "source was reissued", "manifest-2026-06"); err != nil {
		t.Fatal(err)
	}
	var status, evidence string
	if err := fixture.Integration.QueryRow(context.Background(), `SELECT status, evidence_reference FROM reconciliation_items WHERE id=$1`, itemID).Scan(&status, &evidence); err != nil {
		t.Fatal(err)
	}
	if status != "RESOLVED" || evidence != "manifest-2026-06" {
		t.Fatalf("resolved item status=%s evidence=%s", status, evidence)
	}
}

func TestP4AuditStoreIsAppendOnlyAndMaintainsTenantHashChain(t *testing.T) {
	fixture := testsupport.NewSaleFixture(t)
	store, err := securitypostgres.NewAuditStore(fixture.Integration)
	if err != nil {
		t.Fatal(err)
	}
	company := fixture.CompanyID
	first := security.AuditRecord{ID: uuid.New(), ActorID: "auditor-1", ActorRole: security.RoleReadOnlyAudit,
		TenantID: fixture.TenantID, CompanyID: &company, Action: "EVENTS_LISTED", TargetType: "company",
		TargetID: company.String(), Details: map[string]string{"result": "success"}}
	second := security.AuditRecord{ID: uuid.New(), ActorID: "operator-1", ActorRole: security.RoleReplayOperator,
		TenantID: fixture.TenantID, CompanyID: &company, Action: "EVENT_REPLAY_REQUESTED", TargetType: "event",
		TargetID: "event-1", Reason: "manual review", Details: map[string]string{"event_id": "event-1"}}
	if err := store.Append(context.Background(), first); err != nil {
		t.Fatal(err)
	}
	if err := store.Append(context.Background(), second); err != nil {
		t.Fatal(err)
	}
	var firstHash, priorHash, secondHash string
	if err := fixture.Integration.QueryRow(context.Background(), `SELECT record_hash FROM audit_records WHERE id=$1`, first.ID).Scan(&firstHash); err != nil {
		t.Fatal(err)
	}
	if err := fixture.Integration.QueryRow(context.Background(), `SELECT previous_hash, record_hash FROM audit_records WHERE id=$1`, second.ID).Scan(&priorHash, &secondHash); err != nil {
		t.Fatal(err)
	}
	if firstHash == "" || secondHash == "" || priorHash != firstHash {
		t.Fatalf("audit hash chain first=%q prior=%q second=%q", firstHash, priorHash, secondHash)
	}
	if _, err := fixture.Integration.Exec(context.Background(), `UPDATE audit_records SET action='tampered' WHERE id=$1`, second.ID); err == nil {
		t.Fatal("audit record update succeeded")
	}
	if _, err := fixture.Integration.Exec(context.Background(), `DELETE FROM audit_records WHERE id=$1`, second.ID); err == nil {
		t.Fatal("audit record delete succeeded")
	}
}

func newP4Processor(t *testing.T, runtime *testsupport.Runtime, engine port.EngineGateway, validator validation.Validator, policy reliability.RetryPolicy) *orchestration.Processor {
	t.Helper()
	budget, err := reliability.NewRetryBudget(20, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	breaker, err := reliability.NewCircuitBreaker(20, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	processor, err := orchestration.NewProcessor(runtime.Lifecycle, runtime.Normalizer, validator,
		runtime.Identity, runtime.Router, runtime.Mapper, engine, orchestration.ProcessorOptions{
			WorkerID: "p4-worker-" + uuid.NewString(), LeaseDuration: time.Minute,
			EngineTimeout: 2 * time.Second, RetryPolicy: policy, RetryBudget: budget, CircuitBreaker: breaker,
		})
	if err != nil {
		t.Fatal(err)
	}
	return processor
}

func assertLifecycleOutcome(t *testing.T, ctx context.Context, pool *pgxpool.Pool, eventID, expectedStatus, expectedCode string) {
	t.Helper()
	var status, code string
	var retryAttempt int
	if err := pool.QueryRow(ctx, `SELECT status, retry_attempt FROM inbox_events WHERE event_id=$1`, eventID).Scan(&status, &retryAttempt); err != nil {
		t.Fatal(err)
	}
	if status != expectedStatus || retryAttempt != 0 {
		t.Fatalf("status=%s retry_attempt=%d, want %s and no retries", status, retryAttempt, expectedStatus)
	}
	if err := pool.QueryRow(ctx, `SELECT failure_code FROM dead_letter_events WHERE event_id=$1 ORDER BY created_at DESC LIMIT 1`, eventID).Scan(&code); err != nil {
		t.Fatal(err)
	}
	if code != expectedCode {
		t.Fatalf("DLQ failure code=%s, want %s", code, expectedCode)
	}
}

func decimalAmount(value string) decimal.Decimal { return decimal.RequireFromString(value) }
