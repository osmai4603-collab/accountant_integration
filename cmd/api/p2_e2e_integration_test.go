package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accountant_engine/pkg/sdk"
	publicmasterdata "github.com/osmai4603-collab/accountant_engine/pkg/spi/masterdata"
	enginepostgres "github.com/osmai4603-collab/accountant_engine/pkg/storage/postgres"
	"github.com/osmai4603-collab/accountant_integration/internal/connectors"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/gateway"
	"github.com/osmai4603-collab/accountant_integration/internal/identity"
	"github.com/osmai4603-collab/accountant_integration/internal/ingestion"
	"github.com/osmai4603-collab/accountant_integration/internal/mapping"
	"github.com/osmai4603-collab/accountant_integration/internal/normalization"
	"github.com/osmai4603-collab/accountant_integration/internal/orchestration"
	ingestionpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/ingestion"
	orchestrationpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/orchestration"
	"github.com/osmai4603-collab/accountant_integration/internal/routing"
	"github.com/osmai4603-collab/accountant_integration/internal/validation"
	"github.com/osmai4603-collab/accountant_integration/tests/testsupport"
)

// This test is an executable acceptance check for the P2 vertical slice. It
// uses isolated PostgreSQL schemas and the real SDK/PostgreSQL engine adapter.
//
// This is an intentional test-only exception to the production rule that only
// internal/engine/gateway may import accountant_engine: the test must seed an
// isolated engine schema and construct the real engine directly to verify the
// end-to-end posting path. Production entrypoints use gateway.OpenRuntime.
func TestP2VerticalSlicePostsSignedSaleThroughSDK(t *testing.T) {
	integrationDSN := strings.TrimSpace(os.Getenv("INTEGRATION_DB_DSN"))
	engineDSN := strings.TrimSpace(os.Getenv("ENGINE_DB_DSN"))
	if integrationDSN == "" || engineDSN == "" {
		t.Skip("INTEGRATION_DB_DSN and ENGINE_DB_DSN are required for the P2 end-to-end test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	releaseIntegrationDDL, err := testsupport.AcquireSchemaDDL(ctx, integrationDSN)
	if err != nil {
		t.Fatalf("lock integration schema migrations: %v", err)
	}
	defer releaseIntegrationDDL()
	integrationPool := isolatedSchemaPool(t, ctx, integrationDSN, "p2_integration_", true)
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
		migration, err := os.ReadFile(filepath.Join("../../migrations", name))
		if err != nil {
			t.Fatalf("read integration migration %s: %v", name, err)
		}
		if _, err := integrationPool.Exec(ctx, string(migration)); err != nil {
			t.Fatalf("apply integration migration %s: %v", name, err)
		}
	}
	releaseIntegrationDDL()

	releaseSchemaDDL, err := testsupport.AcquireSchemaDDL(ctx, engineDSN)
	if err != nil {
		t.Fatalf("lock accountant_engine schema migration: %v", err)
	}
	defer releaseSchemaDDL()
	enginePool := isolatedSchemaPool(t, ctx, engineDSN, "p2_engine_", false)
	if err := enginepostgres.EnsureSchema(ctx, enginePool); err != nil {
		t.Fatalf("apply accountant_engine migrations: %v", err)
	}
	releaseSchemaDDL()
	engineStorage := enginepostgres.NewWithPool(enginePool)
	t.Cleanup(engineStorage.Close)
	companyID, journalID := uuid.New(), uuid.New()
	cashID, revenueID := uuid.New(), uuid.New()
	yearID, periodID := uuid.New(), uuid.New()
	if err := seedP2EngineMasterData(ctx, engineStorage.MasterDataStore(), companyID, journalID, cashID, revenueID, yearID, periodID); err != nil {
		t.Fatalf("seed engine master data: %v", err)
	}
	engine, err := sdk.NewBuilder(sdk.WithStoragePorts(engineStorage.Ports())).Build(ctx)
	if err != nil {
		t.Fatalf("build accountant_engine SDK: %v", err)
	}
	t.Cleanup(func() {
		if err := engine.CloseWithContext(context.Background()); err != nil {
			t.Errorf("close accountant_engine SDK: %v", err)
		}
	})
	engineGateway, err := gateway.NewSDKGateway(engine, engineStorage)
	if err != nil {
		t.Fatalf("build SDKGateway: %v", err)
	}

	const tenantID = "tenant-p2-e2e"
	const sourceSystem = "pos"
	const ledgerID = "primary"
	const secret = "p2-e2e-test-secret-do-not-use-in-production"
	if _, err := integrationPool.Exec(ctx, `INSERT INTO connected_systems
		(id,tenant_id,company_id,source_system,system_type,status,secret_ref,allowed_ledger_ids)
		VALUES ($1,$2,$3,$4,'POS','ACTIVE','test-secret-ref',$5)`, uuid.New(), tenantID, companyID, sourceSystem, []string{ledgerID}); err != nil {
		t.Fatalf("seed connected system: %v", err)
	}
	effectiveFrom := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	effectiveTo := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	rules, err := json.Marshal(map[string]any{
		"journal_id": journalID, "functional_currency": "SAR", "exchange_rate": "1",
		"cash_account_id": cashID, "revenue_account_id": revenueID,
	})
	if err != nil {
		t.Fatal(err)
	}
	mappingID := uuid.New()
	if _, err := integrationPool.Exec(ctx, `INSERT INTO mapping_configs
		(id,tenant_id,company_id,ledger_id,event_type,version,effective_from,effective_to,mapping_rules,status,created_by)
		VALUES ($1,$2,$3,$4,'commerce.sale.completed',1,$5,$6,$7::jsonb,'ACTIVE','p2-e2e')`,
		mappingID, tenantID, companyID, ledgerID, effectiveFrom, effectiveTo, string(rules)); err != nil {
		t.Fatalf("seed effective mapping: %v", err)
	}

	inboxStore, err := ingestionpostgres.NewInboxStore(integrationPool)
	if err != nil {
		t.Fatal(err)
	}
	inbound, err := ingestion.NewService(inboxStore)
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := connectors.NewWebhookVerifier(connectors.SecretProviderFunc(func(context.Context, string) ([]byte, error) {
		return []byte(secret), nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	receivedAt := time.Now().UTC().Truncate(time.Second)
	effectiveAt := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	body, err := json.Marshal(map[string]any{
		"event_type": "commerce.sale.completed", "schema_version": "1.0",
		"tenant_id": tenantID, "company_id": companyID.String(), "ledger_id": ledgerID,
		"source_event_id": "sale-" + uuid.NewString(), "idempotency_key": "idem-" + uuid.NewString(),
		"occurred_at": effectiveAt, "effective_at": effectiveAt,
		"payload": map[string]any{
			"sale_id": "receipt-100", "currency": "SAR",
			"lines": []any{map[string]any{"line_id": "1", "item_ref": "SKU-1", "quantity": "1", "unit": "each", "unit_price": "100.00", "net_amount": "100.00"}},
			"taxes": []any{}, "discounts": []any{},
			"totals": map[string]string{"subtotal": "100.00", "discount": "0.00", "tax": "0.00", "total": "100.00"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	timestamp := fmt.Sprintf("%d", receivedAt.Unix())
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(timestamp + "."))
	_, _ = mac.Write(body)
	request := httptest.NewRequest(http.MethodPost, "/v1/inbound/pos/events", strings.NewReader(string(body)))
	request.SetPathValue("connector", "pos")
	request.Header.Set(connectors.DefaultTimestampHeader, timestamp)
	request.Header.Set(connectors.DefaultSignatureHeader, hex.EncodeToString(mac.Sum(nil)))
	recorder := httptest.NewRecorder()
	inboundHandler(inbound, verifier).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusAccepted {
		t.Fatalf("inbound HTTP status = %d, body=%s", recorder.Code, recorder.Body.String())
	}
	var accepted struct {
		EventID string `json:"event_id"`
		Status  string `json:"status"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &accepted); err != nil {
		t.Fatalf("decode inbound response: %v", err)
	}
	if accepted.EventID == "" || accepted.Status != "accepted" {
		t.Fatalf("unexpected inbound response: %#v", accepted)
	}

	lifecycle, err := ingestionpostgres.NewLifecycleStore(integrationPool)
	if err != nil {
		t.Fatal(err)
	}
	identityStore, err := orchestrationpostgres.NewIdentityMappingStore(integrationPool)
	if err != nil {
		t.Fatal(err)
	}
	resolver, err := identity.NewResolver(identityStore)
	if err != nil {
		t.Fatal(err)
	}
	mapper, err := mapping.NewService(identityStore, "p2-e2e-worker")
	if err != nil {
		t.Fatal(err)
	}
	processor, err := orchestration.NewProcessor(lifecycle, normalization.NewDefaultRegistry(), validation.NewValidator(), resolver,
		routing.NewSelector(), mapper, engineGateway, orchestration.ProcessorOptions{WorkerID: "p2-e2e-worker", LeaseDuration: time.Minute, EngineTimeout: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	worked, err := processor.ProcessOne(ctx)
	if err != nil || !worked {
		t.Fatalf("ProcessOne() worked=%v err=%v", worked, err)
	}
	var status string
	if err := integrationPool.QueryRow(ctx, `SELECT status FROM inbox_events WHERE event_id=$1`, accepted.EventID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "POSTED" {
		var response string
		_ = integrationPool.QueryRow(ctx, `SELECT COALESCE(response_summary::text,'{}') FROM engine_submissions WHERE event_id=$1 ORDER BY updated_at DESC LIMIT 1`, accepted.EventID).Scan(&response)
		t.Fatalf("integration event status = %s; want POSTED; engine response=%s", status, response)
	}
	var engineEntryID uuid.UUID
	var submissionStatus string
	if err := integrationPool.QueryRow(ctx, `SELECT engine_entry_id,status FROM engine_submissions WHERE event_id=$1 ORDER BY updated_at DESC LIMIT 1`, accepted.EventID).Scan(&engineEntryID, &submissionStatus); err != nil {
		t.Fatal(err)
	}
	if engineEntryID == uuid.Nil || submissionStatus != "POSTED" {
		t.Fatalf("engine submission entry=%s status=%s", engineEntryID, submissionStatus)
	}
	var entryStatus string
	if err := enginePool.QueryRow(ctx, `SELECT status FROM account_moves WHERE id=$1`, engineEntryID).Scan(&entryStatus); err != nil {
		t.Fatalf("read engine journal entry %s: %v", engineEntryID, err)
	}
	if entryStatus != "posted" {
		t.Fatalf("accountant_engine entry status = %s; want posted", entryStatus)
	}
	var lines int
	var debits, credits int64
	if err := enginePool.QueryRow(ctx, `SELECT count(*),sum(functional_debit_minor),sum(functional_credit_minor)
		FROM account_move_lines WHERE move_id=$1`, engineEntryID).Scan(&lines, &debits, &credits); err != nil {
		t.Fatal(err)
	}
	if lines != 2 || debits != 10000 || credits != 10000 {
		t.Fatalf("posted engine lines=%d debit_minor=%d credit_minor=%d; want 2/10000/10000", lines, debits, credits)
	}
}

func isolatedSchemaPool(t *testing.T, ctx context.Context, dsn, prefix string, simpleProtocol bool) *pgxpool.Pool {
	t.Helper()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect to test PostgreSQL: %v", err)
	}
	schema := prefix + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.Exec(ctx, `CREATE SCHEMA "`+schema+`"`); err != nil {
		admin.Close()
		t.Fatalf("create isolated schema: %v", err)
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		_, _ = admin.Exec(ctx, `DROP SCHEMA "`+schema+`" CASCADE`)
		admin.Close()
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	if simpleProtocol {
		config.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		_, _ = admin.Exec(ctx, `DROP SCHEMA "`+schema+`" CASCADE`)
		admin.Close()
		t.Fatalf("connect isolated schema: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := admin.Exec(cleanupCtx, `DROP SCHEMA "`+schema+`" CASCADE`); err != nil {
			t.Errorf("drop isolated schema %s: %v", schema, err)
		}
		admin.Close()
	})
	return pool
}

func seedP2EngineMasterData(ctx context.Context, store publicmasterdata.Store, companyID, journalID, cashID, revenueID, yearID, periodID uuid.UUID) error {
	company := types.CompanyID(companyID)
	if err := store.CreateCompany(ctx, publicmasterdata.Company{ID: company, Code: "P2-" + companyID.String()[:8], LegalName: "P2 E2E Company", FunctionalCurrency: "SAR", PresentationCurrency: "EUR", Active: true}); err != nil {
		return err
	}
	if err := store.CreateJournal(ctx, publicmasterdata.Journal{ID: types.JournalID(journalID), CompanyID: company, Code: "P2-E2E", Name: "P2 End-to-end Journal"}); err != nil {
		return err
	}
	for _, account := range []publicmasterdata.Account{
		{ID: types.AccountID(cashID), CompanyID: company, Code: "P2-CASH", Name: "Cash", Type: publicmasterdata.AccountTypeAsset, NormalBalance: publicmasterdata.NormalBalanceDebit, Currency: "SAR", IsActive: true},
		{ID: types.AccountID(revenueID), CompanyID: company, Code: "P2-REV", Name: "Revenue", Type: publicmasterdata.AccountTypeIncome, NormalBalance: publicmasterdata.NormalBalanceCredit, Currency: "SAR", IsActive: true},
	} {
		if err := store.CreateAccount(ctx, account); err != nil {
			return err
		}
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC)
	if err := store.CreateFiscalYear(ctx, publicmasterdata.FiscalYear{ID: types.FiscalYearID(yearID), CompanyID: company, Name: "FY2026", StartDate: start, EndDate: end, State: publicmasterdata.FiscalYearOpen}); err != nil {
		return err
	}
	return store.CreateFiscalPeriod(ctx, publicmasterdata.FiscalPeriod{ID: types.FiscalPeriodID(periodID), CompanyID: company, FiscalYearID: types.FiscalYearID(yearID), Number: 6, Name: "June 2026", StartDate: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), EndDate: time.Date(2026, 6, 30, 23, 59, 59, 0, time.UTC), State: publicmasterdata.PeriodOpen, Type: publicmasterdata.FiscalPeriodTypeNormal})
}
