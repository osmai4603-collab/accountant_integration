package schema

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	adminpkg "github.com/osmai4603-collab/accountant_integration/internal/admin"
	adminpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/admin"
	ingestionpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/ingestion"
	orchestrationpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/orchestration"
	securitypostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/security"
	testutil "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/testutil"
	"github.com/osmai4603-collab/accountant_integration/internal/reconciliation"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/identity"
	"github.com/osmai4603-collab/accountant_integration/internal/ingestion"
	"github.com/osmai4603-collab/accountant_integration/internal/mapping"
	"github.com/osmai4603-collab/accountant_integration/internal/orchestration"
)

func newIsolatedIntegrationDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("INTEGRATION_DB_DSN"))
	if dsn == "" {
		t.Skip("INTEGRATION_DB_DSN is not set; PostgreSQL integration test not run")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect integration database: %v", err)
	}
	schema := "p2_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.Exec(ctx, `CREATE SCHEMA "`+schema+`"`); err != nil {
		admin.Close()
		t.Fatalf("create isolated test schema: %v", err)
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		admin.Close()
		t.Fatalf("parse integration database config: %v", err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	config.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		_, _ = admin.Exec(ctx, `DROP SCHEMA "`+schema+`" CASCADE`)
		admin.Close()
		t.Fatalf("connect isolated test schema: %v", err)
	}
	for _, name := range []string{
		"000001_init_integration_core.up.sql",
		"000002_align_lifecycle_and_idempotency.up.sql",
		"000003_p4_reliability_governance.up.sql",
		"000004_ufis_foundations_and_dictionaries.up.sql",
		"000005_p6_orchestration.up.sql",
		"000006_p7_admin_versioning.up.sql",
		"000007_p7_reconciliation_items.up.sql",
		"000008_p9_connected_system_ledgers.up.sql",
		"000009_p11_fx_rates.up.sql",
		"000010_p12_connector_framework.up.sql",
		"000011_p13_operations.up.sql",
		"000012_p15_connector_pull_leases.up.sql",
		"000013_p19_inbox_events_pagination_index.up.sql",
		"000014_outbox_fencing_and_terminal_status.up.sql",
		"000015_convoy_unblock_audit.up.sql",
		"000016_engine_submission_failure_details.up.sql",
		"000017_outbox_fencing_token.up.sql",
	} {
		migration, err := os.ReadFile(filepath.Join("../../../../migrations", name))
		if err != nil {
			pool.Close()
			_, _ = admin.Exec(ctx, `DROP SCHEMA "`+schema+`" CASCADE`)
			admin.Close()
			t.Fatalf("read %s: %v", name, err)
		}
		if _, err := pool.Exec(ctx, string(migration)); err != nil {
			pool.Close()
			_, _ = admin.Exec(ctx, `DROP SCHEMA "`+schema+`" CASCADE`)
			admin.Close()
			t.Fatalf("apply %s: %v", name, err)
		}
	}
	t.Cleanup(func() {
		pool.Close()
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		_, _ = admin.Exec(cleanupCtx, `DROP SCHEMA "`+schema+`" CASCADE`)
		admin.Close()
	})
	return pool
}

func testInboxEvent(body []byte, company uuid.UUID, receivedAt time.Time, sourceEventID, idempotencyKey, orderingKey string) ingestion.InboxEvent {
	digest := sha256.Sum256(body)
	return ingestion.InboxEvent{
		Envelope: contracts.EventEnvelope{
			EventID: uuid.NewString(), EventType: "commerce.sale.completed", SchemaVersion: "1.0",
			TenantID: "tenant-p2-test", CompanyID: company.String(), LedgerID: "ledger-p2-test",
			SourceSystem: "pos", SourceEventID: sourceEventID,
			CorrelationID: uuid.NewString(), IdempotencyKey: idempotencyKey,
			OccurredAt: receivedAt, EffectiveAt: receivedAt, ReceivedAt: receivedAt,
			Payload: json.RawMessage(`{"currency":"SAR"}`),
		},
		RawPayload: append([]byte(nil), body...), PayloadDigest: hex.EncodeToString(digest[:]), OrderingKey: orderingKey,
	}
}

func TestInboxStorePersistsRawBytesAndResolvesIdempotency(t *testing.T) {
	pool := newIsolatedIntegrationDB(t)
	store, err := ingestionpostgres.NewInboxStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	company := uuid.New()
	body := []byte(`{"event_type":"commerce.sale.completed","idempotency_key":"idem-1","payload":{"amount":12.50}}`)
	event := testInboxEvent(body, company, time.Now().UTC(), "source-event-1", "idem-1", "")
	first, err := store.Save(context.Background(), event)
	if err != nil || first.Duplicate {
		t.Fatalf("first Save() = %#v, %v", first, err)
	}
	var raw []byte
	if err := pool.QueryRow(context.Background(), `SELECT raw_payload_bytes FROM inbox_events WHERE event_id=$1`, first.EventID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if string(raw) != string(body) {
		t.Fatalf("stored raw bytes differ: %q", raw)
	}

	duplicateEvent := testInboxEvent(body, company, time.Now().UTC(), "source-event-1", "idem-1", "")
	duplicate, err := store.Save(context.Background(), duplicateEvent)
	if err != nil || !duplicate.Duplicate || duplicate.EventID != first.EventID || duplicate.CorrelationID != first.CorrelationID {
		t.Fatalf("duplicate Save() = %#v, %v", duplicate, err)
	}
	conflictBody := []byte(`{"event_type":"commerce.sale.completed","idempotency_key":"idem-1","payload":{"amount":13.00}}`)
	conflictEvent := testInboxEvent(conflictBody, company, time.Now().UTC(), "source-event-2", "idem-1", "")
	if _, err := store.Save(context.Background(), conflictEvent); !errors.Is(err, ingestion.ErrIdempotencyConflict) {
		t.Fatalf("payload conflict error = %v", err)
	}
}

func TestLifecycleStoreEnforcesConvoyAndRejectsStaleFencing(t *testing.T) {
	pool := newIsolatedIntegrationDB(t)
	inbox, _ := ingestionpostgres.NewInboxStore(pool)
	lifecycle, _ := ingestionpostgres.NewLifecycleStore(pool)
	company := uuid.New()
	orderingKey := "convoy-" + uuid.NewString()
	base := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	first, err := inbox.Save(context.Background(), testInboxEvent([]byte(`{"n":1}`), company, base, "convoy-1", "convoy-1", orderingKey))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := inbox.Save(context.Background(), testInboxEvent([]byte(`{"n":2}`), company, base.Add(time.Second), "convoy-2", "convoy-2", orderingKey)); err != nil {
		t.Fatal(err)
	}
	item, ok, err := lifecycle.ClaimNext(context.Background(), "worker-p2-test", time.Minute, orchestration.ClaimPolicy{AllowUFISResumeWhenPostedSetExists: true})
	if err != nil || !ok || item.Envelope.EventID != first.EventID {
		t.Fatalf("ClaimNext() = %#v, %v, %v", item, ok, err)
	}
	if _, ok, err := lifecycle.ClaimNext(context.Background(), "worker-p2-test-2", time.Minute, orchestration.ClaimPolicy{AllowUFISResumeWhenPostedSetExists: true}); err != nil || ok {
		t.Fatalf("later convoy item should remain blocked: ok=%v err=%v", ok, err)
	}
	staleVersion := orchestration.EventTransition{EventID: item.Envelope.EventID, From: contracts.StatusProcessing, To: contracts.StatusTerminalFailed, ExpectedVersion: item.Version - 1, FencingToken: item.FencingToken}
	if _, err := lifecycle.Transition(context.Background(), staleVersion); !errors.Is(err, orchestration.ErrStaleLease) {
		t.Fatalf("stale version error = %v", err)
	}
	staleToken := staleVersion
	staleToken.ExpectedVersion = item.Version
	staleToken.FencingToken = item.FencingToken + 1
	if _, err := lifecycle.Transition(context.Background(), staleToken); !errors.Is(err, orchestration.ErrStaleLease) {
		t.Fatalf("stale fencing token error = %v", err)
	}
	valid := staleToken
	valid.FencingToken = item.FencingToken
	valid.FailureCode = "TEST_TERMINAL_FAILURE"
	valid.FailureClass = "test"
	version, err := lifecycle.Transition(context.Background(), valid)
	if err != nil || version != item.Version+1 {
		t.Fatalf("valid lifecycle transition version=%d err=%v", version, err)
	}
	if _, ok, err := lifecycle.ClaimNext(context.Background(), "worker-p2-terminal-test", time.Minute, orchestration.ClaimPolicy{AllowUFISResumeWhenPostedSetExists: true}); err != nil || ok {
		t.Fatalf("later convoy item should remain blocked after TERMINAL_FAILED: ok=%v err=%v", ok, err)
	}
}

func TestLifecycleStoreAllowsConvoyAfterControlledBypass(t *testing.T) {
	pool := newIsolatedIntegrationDB(t)
	inbox, err := ingestionpostgres.NewInboxStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	lifecycle, err := ingestionpostgres.NewLifecycleStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	adminStore, err := adminpostgres.NewAdminStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	auditStore, err := securitypostgres.NewAuditStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := security.NewVerifier([]byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	replay := &p2BypassReplayStub{}
	recon := &p2BypassReconStub{}
	disc := &p2BypassDiscrepancyStub{}
	adminSvc, err := adminpkg.NewService(adminpkg.Dependencies{
		Events: adminStore, Replay: replay, Convoy: adminStore,
		Reconciliation: recon, Discrepancies: disc, Audit: auditStore, Verifier: verifier,
	})
	if err != nil {
		t.Fatal(err)
	}
	company := uuid.New()
	orderingKey := "convoy-bypass-" + uuid.NewString()
	base := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	first, err := inbox.Save(context.Background(), testInboxEvent([]byte(`{"n":1}`), company, base, "convoy-bypass-1", "convoy-bypass-1", orderingKey))
	if err != nil {
		t.Fatal(err)
	}
	second, err := inbox.Save(context.Background(), testInboxEvent([]byte(`{"n":2}`), company, base.Add(time.Second), "convoy-bypass-2", "convoy-bypass-2", orderingKey))
	if err != nil {
		t.Fatal(err)
	}
	item, ok, err := lifecycle.ClaimNext(context.Background(), "worker-p2-bypass", time.Minute, orchestration.ClaimPolicy{AllowUFISResumeWhenPostedSetExists: true})
	if err != nil || !ok || item.Envelope.EventID != first.EventID {
		t.Fatalf("ClaimNext() = %#v, %v, %v", item, ok, err)
	}
	version, err := lifecycle.Transition(context.Background(), orchestration.EventTransition{
		EventID: item.Envelope.EventID, From: contracts.StatusProcessing, To: contracts.StatusTerminalFailed,
		ExpectedVersion: item.Version, FencingToken: item.FencingToken,
		FailureCode: "TEST_TERMINAL_FAILURE", FailureClass: "test",
	})
	if err != nil || version != item.Version+1 {
		t.Fatalf("terminal transition version=%d err=%v", version, err)
	}
	// Still blocked before bypass (default convoy behavior preserved).
	if _, ok, err := lifecycle.ClaimNext(context.Background(), "worker-p2-bypass-2", time.Minute, orchestration.ClaimPolicy{AllowUFISResumeWhenPostedSetExists: true}); err != nil || ok {
		t.Fatalf("later convoy item should remain blocked before bypass: ok=%v err=%v", ok, err)
	}
	// Controlled, audited bypass via admin.Service.
	principal := security.ActorPrincipal{ActorID: "op-1", TenantID: "tenant-p2-test", CompanyIDs: []uuid.UUID{company}, Roles: []security.Role{security.RoleReplayOperator}}
	if err := adminSvc.BypassConvoyBlock(context.Background(), principal, "corr-bypass-1", adminpkg.BypassConvoyRequest{CompanyID: company, EventID: first.EventID, Reason: "manual unblock after triage"}); err != nil {
		t.Fatalf("BypassConvoyBlock() error = %v", err)
	}
	// Idempotent second call.
	if err := adminSvc.BypassConvoyBlock(context.Background(), principal, "corr-bypass-2", adminpkg.BypassConvoyRequest{CompanyID: company, EventID: first.EventID, Reason: "manual unblock after triage"}); err != nil {
		t.Fatalf("BypassConvoyBlock() second call error = %v", err)
	}
	next, ok, err := lifecycle.ClaimNext(context.Background(), "worker-p2-bypass-3", time.Minute, orchestration.ClaimPolicy{AllowUFISResumeWhenPostedSetExists: true})
	if err != nil || !ok || next.Envelope.EventID != second.EventID {
		t.Fatalf("ClaimNext after bypass = %#v, %v, %v", next, ok, err)
	}
	// Audit record must exist for the bypass.
	var auditCount int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_records WHERE action='CONVOY_BLOCK_BYPASS_REQUESTED' AND target_id=$1`, first.EventID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount < 1 {
		t.Fatalf("expected convoy bypass audit record, got %d", auditCount)
	}
}

type p2BypassReplayStub struct{}

func (p2BypassReplayStub) Replay(context.Context, string, uuid.UUID, string) error { return nil }

type p2BypassReconStub struct{}

func (p2BypassReconStub) Run(context.Context, reconciliation.RunRequest) (reconciliation.Run, error) {
	return reconciliation.Run{}, nil
}

type p2BypassDiscrepancyStub struct{}

func (p2BypassDiscrepancyStub) ResolveDiscrepancy(context.Context, string, uuid.UUID, uuid.UUID, string, string, string) error {
	return nil
}

func TestLifecycleStoreAllowsConvoyAfterNoFinancialImpact(t *testing.T) {
	pool := newIsolatedIntegrationDB(t)
	inbox, err := ingestionpostgres.NewInboxStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	lifecycle, err := ingestionpostgres.NewLifecycleStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	company := uuid.New()
	orderingKey := "convoy-no-impact-" + uuid.NewString()
	base := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	first, err := inbox.Save(context.Background(), testInboxEvent([]byte(`{"n":1}`), company, base, "no-impact-1", "no-impact-1", orderingKey))
	if err != nil {
		t.Fatal(err)
	}
	second, err := inbox.Save(context.Background(), testInboxEvent([]byte(`{"n":2}`), company, base.Add(time.Second), "no-impact-2", "no-impact-2", orderingKey))
	if err != nil {
		t.Fatal(err)
	}

	item, ok, err := lifecycle.ClaimNext(context.Background(), "worker-p1-no-impact", time.Minute, orchestration.ClaimPolicy{AllowUFISResumeWhenPostedSetExists: true})
	if err != nil || !ok || item.Envelope.EventID != first.EventID {
		t.Fatalf("ClaimNext first convoy item = %#v, %v, %v", item, ok, err)
	}
	releaseID := testutil.InsertUFISKnowledgeRelease(t, pool)
	testutil.InsertUFISDecision(t, pool, first.EventID, releaseID, "", "NO_FINANCIAL_IMPACT", 0)
	transition := orchestration.EventTransition{
		EventID:         item.Envelope.EventID,
		From:            contracts.StatusProcessing,
		To:              contracts.StatusNoFinancialImpact,
		ExpectedVersion: item.Version,
		FencingToken:    item.FencingToken,
	}
	if _, err := lifecycle.Transition(context.Background(), transition); err != nil {
		t.Fatalf("transition first convoy item to NO_FINANCIAL_IMPACT: %v", err)
	}

	item, ok, err = lifecycle.ClaimNext(context.Background(), "worker-p1-after-no-impact", time.Minute, orchestration.ClaimPolicy{AllowUFISResumeWhenPostedSetExists: true})
	if err != nil || !ok || item.Envelope.EventID != second.EventID {
		t.Fatalf("ClaimNext later convoy item = %#v, %v, %v", item, ok, err)
	}
}

func TestMappingStoreChecksAuthorizationAndEffectiveWindow(t *testing.T) {
	pool := newIsolatedIntegrationDB(t)
	store, _ := orchestrationpostgres.NewIdentityMappingStore(pool)
	ctx := context.Background()
	company, mappingID := uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO connected_systems (id,tenant_id,company_id,source_system,system_type,status,allowed_ledger_ids) VALUES ($1,$2,$3,$4,$5,'ACTIVE',$6)`, uuid.New(), "tenant-p2-test", company, "pos", "POS", []string{"ledger-p2-test"}); err != nil {
		t.Fatal(err)
	}

	binding, err := store.ActiveBinding(ctx, "pos", "tenant-p2-test", company)
	if err != nil || binding.CompanyID != company {
		t.Fatalf("ActiveBinding() = %#v, %v", binding, err)
	}
	if _, err := store.ActiveBinding(ctx, "pos", "tenant-p2-test", uuid.New()); !errors.Is(err, identity.ErrUnauthorizedSourceBinding) {
		t.Fatalf("unauthorized binding error = %v", err)
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	rules := []byte(`{"journal_id":"` + uuid.NewString() + `"}`)
	if _, err := pool.Exec(ctx, `INSERT INTO mapping_configs (id,tenant_id,company_id,ledger_id,event_type,version,effective_from,effective_to,mapping_rules,status,created_by) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,'ACTIVE','test')`, mappingID, binding.TenantID, company, "ledger-p2-test", "commerce.sale.completed", 1, start, end, string(rules)); err != nil {
		t.Fatal(err)
	}
	tenant := identity.TenantContext{TenantID: binding.TenantID, CompanyID: company, LedgerID: "ledger-p2-test", SourceSystem: "pos"}
	selected, err := store.EffectiveMapping(ctx, tenant, "commerce.sale.completed", start)
	if err != nil || selected.ID != mappingID || selected.Version != 1 {
		t.Fatalf("effective mapping at inclusive start = %#v, %v", selected, err)
	}
	if _, err := store.EffectiveMapping(ctx, tenant, "commerce.sale.completed", end); !errors.Is(err, mapping.ErrMappingNotFound) {
		t.Fatalf("effective mapping at exclusive end error = %v", err)
	}
}

func TestDerivedMappingStoreUsesScopePrecedenceAndFallback(t *testing.T) {
	pool := newIsolatedIntegrationDB(t)
	store, err := orchestrationpostgres.NewIdentityMappingStore(pool)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	company := uuid.New()
	effectiveFrom := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	insert := func(scope, tenant string, companyID *uuid.UUID, code string) {
		t.Helper()
		var tenantValue, companyValue any
		if tenant != "" {
			tenantValue = tenant
		}
		if companyID != nil {
			companyValue = *companyID
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO ufis_accounting_mappings (
				id, mapping_id, version, financial_event_code, name_ar, description,
				journal_template, functional_currency, scope_type, tenant_id, company_id,
				effective_from, created_by
			) VALUES ($1,$2,'1','SALE_REVENUE',$3,'test mapping','{}'::jsonb,'SAR',$4,$5,$6,$7,'test')`,
			uuid.New(), code, code, scope, tenantValue, companyValue, effectiveFrom); err != nil {
			t.Fatalf("insert %s mapping: %v", scope, err)
		}
	}
	insert("GLOBAL", "", nil, "global-map")
	insert("TENANT", "tenant-a", nil, "tenant-map")
	insert("COMPANY", "tenant-a", &company, "company-map")

	selected, err := store.EffectiveDerivedMapping(ctx, identity.TenantContext{TenantID: "tenant-a", CompanyID: company}, "SALE_REVENUE", effectiveFrom.Add(time.Hour))
	if err != nil || selected.MappingID != "company-map" {
		t.Fatalf("company lookup = %q, %v; want company-map", selected.MappingID, err)
	}
	selected, err = store.EffectiveDerivedMapping(ctx, identity.TenantContext{TenantID: "tenant-a", CompanyID: uuid.New()}, "SALE_REVENUE", effectiveFrom.Add(time.Hour))
	if err != nil || selected.MappingID != "tenant-map" {
		t.Fatalf("tenant fallback = %q, %v; want tenant-map", selected.MappingID, err)
	}
	selected, err = store.EffectiveDerivedMapping(ctx, identity.TenantContext{TenantID: "tenant-b", CompanyID: uuid.New()}, "SALE_REVENUE", effectiveFrom.Add(time.Hour))
	if err != nil || selected.MappingID != "global-map" {
		t.Fatalf("global fallback = %q, %v; want global-map", selected.MappingID, err)
	}
}

func TestP2OutboxLeaseFencingAndTerminalMigration(t *testing.T) {
	pool := newIsolatedIntegrationDB(t)
	ctx := context.Background()
	store, err := ingestionpostgres.NewOutboxStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO outbox_messages
		(id,event_id,destination,payload,status,attempt_count,idempotency_key)
		VALUES ($1,'event-p2','https://receiver.example.test/notify',$2::jsonb,'PENDING',0,'event-p2:POSTED')`,
		id, `{"event_id":"event-p2"}`); err != nil {
		t.Fatalf("seed outbox message: %v", err)
	}
	message, ok, err := store.ClaimNext(ctx, "worker-a", time.Minute)
	if err != nil || !ok || message.ID != id.String() {
		t.Fatalf("claim outbox message: ok=%v id=%q err=%v", ok, message.ID, err)
	}
	if err := store.MarkDelivered(ctx, message.ID, "sha256=test", "worker-b", message.FencingToken); err == nil {
		t.Fatal("stale worker delivered an outbox message")
	}
	if err := store.MarkRetry(ctx, message.ID, time.Now().Add(time.Minute), "PUBLISH_FAILED", "worker-b", message.FencingToken); err == nil {
		t.Fatal("stale worker scheduled an outbox retry")
	}
	if err := store.MarkDeadLetter(ctx, message.ID, "OUTBOX_ATTEMPTS_EXHAUSTED", "worker-b", message.FencingToken); err == nil {
		t.Fatal("stale worker dead-lettered an outbox message")
	}
	if message.FencingToken > 0 {
		if err := store.MarkDelivered(ctx, message.ID, "sha256=stale", "worker-a", message.FencingToken-1); err == nil {
			t.Fatal("stale fencing token delivered an outbox message")
		}
	}
	if err := store.MarkDeadLetter(ctx, message.ID, "OUTBOX_ATTEMPTS_EXHAUSTED", "worker-a", message.FencingToken); err != nil {
		t.Fatalf("lease owner dead-lettered message: %v", err)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM outbox_messages WHERE id=$1`, id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "DEAD_LETTER" {
		t.Fatalf("terminal outbox status=%q", status)
	}

	testutil.ApplyMigrationFile(t, pool, "000014_outbox_fencing_and_terminal_status.down.sql")
	if err := pool.QueryRow(ctx, `SELECT status FROM outbox_messages WHERE id=$1`, id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "RETRY_WAIT" {
		t.Fatalf("down migration status=%q, want RETRY_WAIT", status)
	}
	testutil.ApplyMigrationFile(t, pool, "000014_outbox_fencing_and_terminal_status.up.sql")
	if _, err := pool.Exec(ctx, `UPDATE outbox_messages SET status='DEAD_LETTER' WHERE id=$1`, id); err != nil {
		t.Fatalf("up migration did not restore DEAD_LETTER status: %v", err)
	}
}

func TestP9LedgerAuthorizationMigrationPreservesExistingConnectedSystems(t *testing.T) {
	pool := newIsolatedIntegrationDB(t)
	ctx := context.Background()
	id := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO connected_systems
		(id,tenant_id,company_id,source_system,system_type,status,allowed_ledger_ids)
		VALUES ($1,'tenant-p9-test',$2,'pos','POS','ACTIVE',$3)`,
		id, uuid.New(), []string{"ledger-a"}); err != nil {
		t.Fatalf("seed connected system: %v", err)
	}

	testutil.ApplyMigrationFile(t, pool, "000008_p9_connected_system_ledgers.down.sql")
	var sourceSystem, tenantID string
	if err := pool.QueryRow(ctx, `SELECT source_system,tenant_id FROM connected_systems WHERE id=$1`, id).Scan(&sourceSystem, &tenantID); err != nil {
		t.Fatalf("read connected system after down migration: %v", err)
	}
	if sourceSystem != "pos" || tenantID != "tenant-p9-test" {
		t.Fatalf("down migration changed existing binding: source=%q tenant=%q", sourceSystem, tenantID)
	}

	testutil.ApplyMigrationFile(t, pool, "000008_p9_connected_system_ledgers.up.sql")
	var allowedLedgerIDs []string
	if err := pool.QueryRow(ctx, `SELECT allowed_ledger_ids FROM connected_systems WHERE id=$1`, id).Scan(&allowedLedgerIDs); err != nil {
		t.Fatalf("read ledger allowlist after up migration: %v", err)
	}
	if len(allowedLedgerIDs) != 0 {
		t.Fatalf("re-added allowlist = %#v, want fail-closed empty default", allowedLedgerIDs)
	}
	if err := CheckIntegrationSchema(ctx, pool); err != nil {
		t.Fatalf("schema readiness after migration cycle: %v", err)
	}
}
