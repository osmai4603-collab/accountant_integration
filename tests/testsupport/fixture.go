package testsupport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accountant_engine/pkg/sdk"
	publicmasterdata "github.com/osmai4603-collab/accountant_engine/pkg/spi/masterdata"
	enginepostgres "github.com/osmai4603-collab/accountant_engine/pkg/storage/postgres"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/gateway"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
	"github.com/osmai4603-collab/accountant_integration/internal/identity"
	"github.com/osmai4603-collab/accountant_integration/internal/ingestion"
	"github.com/osmai4603-collab/accountant_integration/internal/mapping"
	"github.com/osmai4603-collab/accountant_integration/internal/normalization"
	"github.com/osmai4603-collab/accountant_integration/internal/orchestration"
	ingestionpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/ingestion"
	orchestrationpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/orchestration"
	"github.com/osmai4603-collab/accountant_integration/internal/routing"
	"github.com/osmai4603-collab/accountant_integration/internal/validation"
)

const (
	DefaultSourceSystem = "pos"
	DefaultLedgerID     = "primary"
)

type SaleFixture struct {
	IntegrationDSN string
	EngineDSN      string
	Integration    *pgxpool.Pool
	EnginePool     *pgxpool.Pool
	EngineStorage  *enginepostgres.Adapter

	TenantID      string
	CompanyID     uuid.UUID
	JournalID     uuid.UUID
	CashAccountID uuid.UUID
	RevenueID     uuid.UUID
	CostCenterID  uuid.UUID
	MappingID     uuid.UUID
	LedgerID      string
	SourceSystem  string
	EffectiveAt   time.Time
}

type Runtime struct {
	Fixture    *SaleFixture
	Engine     sdk.Engine
	Gateway    port.EngineGateway
	Inbox      *ingestionpostgres.InboxStore
	Lifecycle  *ingestionpostgres.LifecycleStore
	Identity   *identity.Resolver
	Mapper     *mapping.Service
	Normalizer normalization.Normalizer
	Validator  validation.Validator
	Router     routing.RouteSelector
}

func RequiredDSNs(t *testing.T) (string, string) {
	t.Helper()
	integrationDSN := strings.TrimSpace(os.Getenv("INTEGRATION_DB_DSN"))
	engineDSN := strings.TrimSpace(os.Getenv("ENGINE_DB_DSN"))
	if integrationDSN == "" || engineDSN == "" {
		t.Skip("INTEGRATION_DB_DSN and ENGINE_DB_DSN are required for P3 PostgreSQL tests")
	}
	return integrationDSN, engineDSN
}

func NewSaleFixture(t *testing.T) *SaleFixture {
	t.Helper()
	integrationDSN, engineDSN := RequiredDSNs(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	integrationPool := newIntegrationPool(t, ctx, integrationDSN)
	enginePool, engineStorage := newEngineStorage(t, ctx, engineDSN)
	fixture := &SaleFixture{
		IntegrationDSN: dsnWithSearchPath(integrationDSN, integrationPool.Config().ConnConfig.RuntimeParams["search_path"]),
		EngineDSN:      dsnWithSearchPath(engineDSN, enginePool.Config().ConnConfig.RuntimeParams["search_path"]),
		Integration:    integrationPool,
		EnginePool:     enginePool,
		EngineStorage:  engineStorage,
		TenantID:       "tenant-p3-" + uuid.NewString()[:8],
		CompanyID:      uuid.New(),
		JournalID:      uuid.New(),
		CashAccountID:  uuid.New(),
		RevenueID:      uuid.New(),
		CostCenterID:   uuid.New(),
		MappingID:      uuid.New(),
		LedgerID:       DefaultLedgerID,
		SourceSystem:   DefaultSourceSystem,
		EffectiveAt:    time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC),
	}
	if err := fixture.seedEngineMasterData(ctx); err != nil {
		t.Fatalf("seed accountant_engine master data: %v", err)
	}
	if err := fixture.seedIntegrationMapping(ctx); err != nil {
		t.Fatalf("seed integration tenant and mapping: %v", err)
	}
	return fixture
}

// NewRuntime constructs the real engine for test fixtures. This is an
// intentional test-only exception to the production boundary; production
// entrypoints must use gateway.OpenRuntime instead.
func (f *SaleFixture) NewRuntime(t *testing.T) *Runtime {
	t.Helper()
	engine, err := sdk.NewBuilder(sdk.WithStoragePorts(f.EngineStorage.Ports())).Build(context.Background())
	if err != nil {
		t.Fatalf("build accountant_engine SDK: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := engine.CloseWithContext(ctx); err != nil {
			t.Errorf("close accountant_engine SDK: %v", err)
		}
	})
	engineGateway, err := gateway.NewSDKGateway(engine, f.EngineStorage)
	if err != nil {
		t.Fatalf("build SDKGateway: %v", err)
	}
	return f.NewRuntimeWithGateway(t, engine, engineGateway)
}

func (f *SaleFixture) NewRuntimeWithGateway(t *testing.T, engine sdk.Engine, engineGateway port.EngineGateway) *Runtime {
	t.Helper()
	inbox, err := ingestionpostgres.NewInboxStore(f.Integration)
	if err != nil {
		t.Fatal(err)
	}
	lifecycle, err := ingestionpostgres.NewLifecycleStore(f.Integration)
	if err != nil {
		t.Fatal(err)
	}
	identityStore, err := orchestrationpostgres.NewIdentityMappingStore(f.Integration)
	if err != nil {
		t.Fatal(err)
	}
	resolver, err := identity.NewResolver(identityStore)
	if err != nil {
		t.Fatal(err)
	}
	mapper, err := mapping.NewService(identityStore, "p3-integration-test-worker")
	if err != nil {
		t.Fatal(err)
	}
	return &Runtime{
		Fixture: f, Engine: engine, Gateway: engineGateway, Inbox: inbox, Lifecycle: lifecycle,
		Identity: resolver, Mapper: mapper, Normalizer: normalization.NewDefaultRegistry(),
		Validator: validation.NewValidator(), Router: routing.NewSelector(),
	}
}

func (r *Runtime) NewProcessor(t *testing.T, engine port.EngineGateway) *orchestration.Processor {
	t.Helper()
	if engine == nil {
		engine = r.Gateway
	}
	processor, err := orchestration.NewProcessor(
		r.Lifecycle, r.Normalizer, r.Validator, r.Identity, r.Router, r.Mapper, engine,
		orchestration.ProcessorOptions{WorkerID: "p3-integration-test-worker", LeaseDuration: time.Minute, EngineTimeout: 2 * time.Second},
	)
	if err != nil {
		t.Fatalf("build event processor: %v", err)
	}
	return processor
}

func (r *Runtime) CommandForEnvelope(ctx context.Context, envelope contracts.EventEnvelope) (port.EngineCommand, error) {
	canonical, err := r.Normalizer.Normalize(ctx, envelope)
	if err != nil {
		return port.EngineCommand{}, err
	}
	if report := r.Validator.Validate(ctx, canonical); !report.Valid() {
		return port.EngineCommand{}, fmt.Errorf("sale validation failed: %s", report.Detail)
	}
	companyID, err := uuid.Parse(envelope.CompanyID)
	if err != nil {
		return port.EngineCommand{}, err
	}
	tenant, err := r.Identity.Resolve(ctx, envelope.SourceSystem, envelope.TenantID, companyID, envelope.LedgerID)
	if err != nil {
		return port.EngineCommand{}, err
	}
	route, err := r.Router.Select(ctx, canonical)
	if err != nil {
		return port.EngineCommand{}, err
	}
	mapped, err := r.Mapper.Map(ctx, tenant, canonical, route)
	if err != nil {
		return port.EngineCommand{}, err
	}
	return mapped.Command, nil
}

func (f *SaleFixture) NewSaleBody(t *testing.T, idempotencyKey, sourceEventID, amount string, companyID uuid.UUID) []byte {
	t.Helper()
	if companyID == uuid.Nil {
		companyID = f.CompanyID
	}
	body, err := json.Marshal(map[string]any{
		"event_type": "commerce.sale.completed", "schema_version": "1.0",
		"tenant_id": f.TenantID, "company_id": companyID.String(), "ledger_id": f.LedgerID,
		"source_event_id": sourceEventID, "idempotency_key": idempotencyKey,
		"occurred_at": f.EffectiveAt, "effective_at": f.EffectiveAt,
		"payload": map[string]any{
			"sale_id": sourceEventID, "currency": "SAR",
			"dimensions": map[string]string{"cost_center": "retail"},
			"lines": []any{map[string]any{
				"line_id": "1", "item_ref": "SKU-1", "quantity": "1", "unit": "each",
				"unit_price": amount, "net_amount": amount,
			}},
			"taxes": []any{}, "discounts": []any{},
			"totals": map[string]string{"subtotal": amount, "discount": "0.00", "tax": "0.00", "total": amount},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func (f *SaleFixture) AcceptSale(ctx context.Context, body []byte, idempotencyKey string) (ingestion.AcceptResult, error) {
	return f.AcceptSaleWithTraceparent(ctx, body, idempotencyKey, "")
}

func (f *SaleFixture) AcceptSaleWithTraceparent(ctx context.Context, body []byte, idempotencyKey, traceparent string) (ingestion.AcceptResult, error) {
	inbox, err := ingestionpostgres.NewInboxStore(f.Integration)
	if err != nil {
		return ingestion.AcceptResult{}, err
	}
	service, err := ingestion.NewService(inbox)
	if err != nil {
		return ingestion.AcceptResult{}, err
	}
	return service.Accept(ctx, ingestion.InboundMessage{
		SourceSystem: f.SourceSystem, Body: body, Traceparent: traceparent, ReceivedAt: time.Now().UTC(),
	}, idempotencyKey)
}

func (f *SaleFixture) LoadEnvelope(ctx context.Context, eventID string) (contracts.EventEnvelope, error) {
	var raw []byte
	if err := f.Integration.QueryRow(ctx, `SELECT envelope FROM inbox_events WHERE event_id=$1`, eventID).Scan(&raw); err != nil {
		return contracts.EventEnvelope{}, err
	}
	var envelope contracts.EventEnvelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return contracts.EventEnvelope{}, err
	}
	return envelope, nil
}

func (f *SaleFixture) seedEngineMasterData(ctx context.Context) error {
	store := f.EngineStorage.MasterDataStore()
	company := types.CompanyID(f.CompanyID)
	if err := store.CreateCompany(ctx, publicmasterdata.Company{
		ID: company, Code: "P3-" + f.CompanyID.String()[:8], LegalName: "P3 Integration Company",
		FunctionalCurrency: "SAR", PresentationCurrency: "SAR", Active: true,
	}); err != nil {
		return err
	}
	if err := store.CreateJournal(ctx, publicmasterdata.Journal{
		ID: types.JournalID(f.JournalID), CompanyID: company, Code: "P3-SALES", Name: "P3 Sales Journal",
	}); err != nil {
		return err
	}
	for _, account := range []publicmasterdata.Account{
		{ID: types.AccountID(f.CashAccountID), CompanyID: company, Code: "P3-CASH", Name: "Cash", Type: publicmasterdata.AccountTypeAsset, NormalBalance: publicmasterdata.NormalBalanceDebit, Currency: "SAR", IsActive: true},
		{ID: types.AccountID(f.RevenueID), CompanyID: company, Code: "P3-REV", Name: "Revenue", Type: publicmasterdata.AccountTypeIncome, NormalBalance: publicmasterdata.NormalBalanceCredit, Currency: "SAR", IsActive: true},
	} {
		if err := store.CreateAccount(ctx, account); err != nil {
			return err
		}
	}
	if err := f.EngineStorage.Driver().CreateCostCenter(ctx, publicmasterdata.CostCenter{
		ID: types.CostCenterID(f.CostCenterID), CompanyID: company, Code: "P3-RETAIL", Name: "Retail store", Active: true,
	}); err != nil {
		return err
	}
	yearID := uuid.New()
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC)
	if err := store.CreateFiscalYear(ctx, publicmasterdata.FiscalYear{
		ID: types.FiscalYearID(yearID), CompanyID: company, Name: "FY2026",
		StartDate: start, EndDate: end, State: publicmasterdata.FiscalYearOpen,
	}); err != nil {
		return err
	}
	return store.CreateFiscalPeriod(ctx, publicmasterdata.FiscalPeriod{
		ID: types.FiscalPeriodID(uuid.New()), CompanyID: company, FiscalYearID: types.FiscalYearID(yearID),
		Number: 6, Name: "June 2026", StartDate: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
		EndDate: time.Date(2026, 6, 30, 23, 59, 59, 0, time.UTC), State: publicmasterdata.PeriodOpen,
		Type: publicmasterdata.FiscalPeriodTypeNormal,
	})
}

func (f *SaleFixture) seedIntegrationMapping(ctx context.Context) error {
	if _, err := f.Integration.Exec(ctx, `INSERT INTO connected_systems
		(id,tenant_id,company_id,source_system,system_type,status,secret_ref,allowed_ledger_ids)
		VALUES ($1,$2,$3,$4,'POS','ACTIVE',NULL,$5)`,
		uuid.New(), f.TenantID, f.CompanyID, f.SourceSystem, []string{f.LedgerID}); err != nil {
		return err
	}
	rules, err := json.Marshal(map[string]any{
		"journal_id": f.JournalID, "functional_currency": "SAR", "exchange_rate": "1",
		"cash_account_id": f.CashAccountID, "revenue_account_id": f.RevenueID,
		"dimension_crosswalks": map[string]any{
			"cost_center": map[string]any{"retail": map[string]any{"cost_center_id": f.CostCenterID}},
		},
	})
	if err != nil {
		return err
	}
	_, err = f.Integration.Exec(ctx, `INSERT INTO mapping_configs
		(id,tenant_id,company_id,ledger_id,event_type,version,effective_from,effective_to,mapping_rules,status,created_by)
		VALUES ($1,$2,$3,$4,'commerce.sale.completed',1,$5,$6,$7::jsonb,'ACTIVE','p3-integration-test')`,
		f.MappingID, f.TenantID, f.CompanyID, f.LedgerID,
		time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), string(rules))
	return err
}

func newIntegrationPool(t *testing.T, ctx context.Context, dsn string) *pgxpool.Pool {
	t.Helper()
	releaseSchemaDDL, err := AcquireSchemaDDL(ctx, dsn)
	if err != nil {
		t.Fatalf("lock integration schema migrations: %v", err)
	}
	defer releaseSchemaDDL()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect to integration PostgreSQL: %v", err)
	}
	schema := "p3_integration_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.Exec(ctx, `CREATE SCHEMA "`+schema+`"`); err != nil {
		admin.Close()
		t.Fatalf("create isolated integration schema: %v", err)
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		dropSchema(t, admin, schema)
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	config.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		dropSchema(t, admin, schema)
		t.Fatalf("connect isolated integration schema: %v", err)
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
		migration, err := os.ReadFile(filepath.Join(repoRoot(), "migrations", name))
		if err != nil {
			pool.Close()
			dropSchema(t, admin, schema)
			t.Fatalf("read migration %s: %v", name, err)
		}
		if _, err := pool.Exec(ctx, string(migration)); err != nil {
			pool.Close()
			dropSchema(t, admin, schema)
			t.Fatalf("apply migration %s: %v", name, err)
		}
	}
	t.Cleanup(func() {
		pool.Close()
		dropSchema(t, admin, schema)
	})
	return pool
}

func newEngineStorage(t *testing.T, ctx context.Context, dsn string) (*pgxpool.Pool, *enginepostgres.Adapter) {
	t.Helper()
	releaseSchemaDDL, err := AcquireSchemaDDL(ctx, dsn)
	if err != nil {
		t.Fatalf("lock engine schema migrations: %v", err)
	}
	defer releaseSchemaDDL()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect to engine PostgreSQL: %v", err)
	}
	schema := "p3_engine_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.Exec(ctx, `CREATE SCHEMA "`+schema+`"`); err != nil {
		admin.Close()
		t.Fatalf("create isolated engine schema: %v", err)
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		dropSchema(t, admin, schema)
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		dropSchema(t, admin, schema)
		t.Fatalf("connect isolated engine schema: %v", err)
	}
	if err := enginepostgres.EnsureSchema(ctx, pool); err != nil {
		pool.Close()
		dropSchema(t, admin, schema)
		t.Fatalf("apply accountant_engine migrations: %v", err)
	}
	storage := enginepostgres.NewWithPool(pool)
	t.Cleanup(func() {
		storage.Close()
		dropSchema(t, admin, schema)
	})
	return pool, storage
}

// AcquireSchemaDDL serializes test schema creation and migrations that touch
// database-wide PostgreSQL objects such as extensions and operator classes.
// The lock is advisory and is released by the returned function.
func AcquireSchemaDDL(ctx context.Context, dsn string) (func(), error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("open schema lock connection: %w", err)
	}
	connection, err := pool.Acquire(ctx)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("acquire schema lock connection: %w", err)
	}
	if _, err := connection.Exec(ctx, `SELECT pg_advisory_lock(hashtextextended('accountant-integration:test-schema-ddl',0))`); err != nil {
		connection.Release()
		pool.Close()
		return nil, fmt.Errorf("acquire schema DDL advisory lock: %w", err)
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			releaseCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_, _ = connection.Exec(releaseCtx, `SELECT pg_advisory_unlock(hashtextextended('accountant-integration:test-schema-ddl',0))`)
			connection.Release()
			pool.Close()
		})
	}, nil
}

func dropSchema(t *testing.T, admin *pgxpool.Pool, schema string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var err error
	for attempt := 0; attempt < 4; attempt++ {
		_, err = admin.Exec(ctx, `DROP SCHEMA "`+schema+`" CASCADE`)
		if err == nil {
			admin.Close()
			return
		}
		var postgresErr *pgconn.PgError
		if !errors.As(err, &postgresErr) || postgresErr.Code != "40P01" || attempt == 3 {
			break
		}
		time.Sleep(time.Duration(attempt+1) * 50 * time.Millisecond)
	}
	if err != nil {
		t.Errorf("drop isolated schema: %v", err)
	}
	admin.Close()
}

func repoRoot() string {
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		panic("cannot locate testsupport source file")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(source), "../.."))
}

func dsnWithSearchPath(dsn, schema string) string {
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		parsed, err := url.Parse(dsn)
		if err != nil {
			panic("invalid PostgreSQL URI")
		}
		query := parsed.Query()
		query.Set("search_path", schema)
		parsed.RawQuery = query.Encode()
		return parsed.String()
	}
	return strings.TrimSpace(dsn) + " search_path=" + schema
}
