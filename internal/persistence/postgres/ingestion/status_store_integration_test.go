package ingestion

import (
	"context"
	"errors"
	testutil "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/testutil"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/connectors"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/ingestion"
	connectorpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/connectors"
)

func TestStatusStoreLookupEnforcesConnectorTenantCompanyScope(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	store, err := NewStatusStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	companyA, companyB := uuid.New(), uuid.New()
	entryID := uuid.New()
	base := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

	insertStatusEvent(t, pool, "tenant-a", companyA, "posted-event", "pos", "POSTED", base)
	insertStatusEvent(t, pool, "tenant-a", companyA, "accepted-event", "pos", "ACCEPTED", base)
	insertStatusEvent(t, pool, "tenant-a", companyA, "other-connector-event", "erp", "POSTED", base)
	if _, err := pool.Exec(ctx, `
		INSERT INTO engine_submissions (id,event_id,idempotency_key,engine_entry_id,status)
		VALUES ($1,'posted-event','idem-posted',$2,'POSTED'),
		       ($3,'accepted-event','idem-accepted',$2,'POSTED')`,
		uuid.New(), entryID, uuid.New()); err != nil {
		t.Fatalf("insert engine submissions: %v", err)
	}

	query := ingestion.StatusQuery{TenantID: "tenant-a", CompanyID: companyA, SourceSystem: "pos", EventID: "posted-event"}
	got, err := store.LookupStatus(ctx, query)
	if err != nil {
		t.Fatalf("LookupStatus() error = %v", err)
	}
	if got.EventID != "posted-event" || got.Status != contracts.StatusPosted || got.PostedEntryID != entryID.String() {
		t.Fatalf("LookupStatus() = %#v, want POSTED with entry %s", got, entryID)
	}

	query.EventID = "accepted-event"
	got, err = store.LookupStatus(ctx, query)
	if err != nil {
		t.Fatalf("LookupStatus(accepted) error = %v", err)
	}
	if got.Status != contracts.StatusAccepted || got.PostedEntryID != "" {
		t.Fatalf("accepted status was exposed as posted: %#v", got)
	}

	wrongScopeQueries := []ingestion.StatusQuery{
		{TenantID: "tenant-other", CompanyID: companyA, SourceSystem: "pos", EventID: "posted-event"},
		{TenantID: "tenant-a", CompanyID: companyB, SourceSystem: "pos", EventID: "posted-event"},
		{TenantID: "tenant-a", CompanyID: companyA, SourceSystem: "erp", EventID: "posted-event"},
		{TenantID: "tenant-a", CompanyID: companyA, SourceSystem: "pos", EventID: "other-connector-event"},
	}
	for _, wrong := range wrongScopeQueries {
		if _, err := store.LookupStatus(ctx, wrong); !errors.Is(err, ingestion.ErrStatusNotFound) {
			t.Errorf("LookupStatus(%#v) error = %v, want not found", wrong, err)
		}
	}
}

func TestPostgresWebhookStatusSecretsRequireActiveExactScope(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	ctx := context.Background()
	companyID, systemID := uuid.New(), uuid.New()
	t.Setenv("CONNECTOR_SECRET_REF_P17_STATUS", "p17-status-secret")
	t.Setenv("CONNECTOR_SECRET_REF_P17_STATUS_OLD", "p17-status-secret-old")
	if _, err := pool.Exec(ctx, `
		INSERT INTO connected_systems (id,tenant_id,company_id,source_system,system_type,status,secret_ref)
		VALUES ($1,'tenant-p17',$2,'p17-pos','POS','ACTIVE','p17/status')`, systemID, companyID); err != nil {
		t.Fatalf("insert connected system: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE connected_systems
		SET previous_secret_ref='p17/status-old',secret_grace_until=NOW()+INTERVAL '1 minute'
		WHERE id=$1`, systemID); err != nil {
		t.Fatalf("set previous connector secret: %v", err)
	}
	provider, err := connectorpostgres.NewPostgresWebhookSecretProvider(pool, connectorpostgres.EnvSecretRefResolver{}, connectors.EnvSecretProvider{})
	if err != nil {
		t.Fatal(err)
	}
	candidates, err := provider.StatusSecretCandidates(ctx, "p17-pos", "tenant-p17", companyID)
	if err != nil || len(candidates) != 1 || string(candidates[0].Current) != "p17-status-secret" ||
		string(candidates[0].Previous) != "p17-status-secret-old" || candidates[0].GraceUntil.IsZero() {
		t.Fatalf("StatusSecretCandidates() candidates=%#v error=%v", candidates, err)
	}

	wrongScopes := []struct {
		sourceSystem string
		tenantID     string
		companyID    uuid.UUID
	}{
		{sourceSystem: "p17-pos", tenantID: "tenant-other", companyID: companyID},
		{sourceSystem: "p17-pos", tenantID: "tenant-p17", companyID: uuid.New()},
		{sourceSystem: "other-pos", tenantID: "tenant-p17", companyID: companyID},
	}
	for _, scope := range wrongScopes {
		if _, err := provider.StatusSecretCandidates(ctx, scope.sourceSystem, scope.tenantID, scope.companyID); !errors.Is(err, connectors.ErrUnknownConnector) {
			t.Errorf("StatusSecretCandidates(%#v) error = %v, want unknown connector", scope, err)
		}
	}
	t.Setenv("CONNECTOR_LEGACY_POS_HMAC_SECRET", "source-wide-secret")
	legacyCompanyID := uuid.New()
	if _, err := pool.Exec(ctx, `
		INSERT INTO connected_systems (id,tenant_id,company_id,source_system,system_type,status)
		VALUES ($1,'tenant-legacy',$2,'legacy-pos','POS','ACTIVE')`, uuid.New(), legacyCompanyID); err != nil {
		t.Fatalf("insert legacy connector: %v", err)
	}
	if _, err := provider.StatusSecretCandidates(ctx, "legacy-pos", "tenant-legacy", legacyCompanyID); !errors.Is(err, connectors.ErrUnknownConnector) {
		t.Fatalf("status lookup accepted source-wide secret without a connector secret_ref: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE connected_systems SET status='SUSPENDED' WHERE id=$1`, systemID); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.StatusSecretCandidates(ctx, "p17-pos", "tenant-p17", companyID); !errors.Is(err, connectors.ErrUnknownConnector) {
		t.Fatalf("suspended connector secret lookup error = %v, want unknown connector", err)
	}
}

func insertStatusEvent(t *testing.T, pool *pgxpool.Pool, tenantID string, companyID uuid.UUID, eventID, sourceSystem, status string, at time.Time) {
	// Kept local to this test so it can vary the source-system binding.
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO inbox_events (
			event_id,event_type,schema_version,tenant_id,company_id,ledger_id,
			source_system,source_event_id,correlation_id,idempotency_key,
			occurred_at,effective_at,received_at,status,raw_payload,envelope,
			payload_digest,raw_payload_bytes
		) VALUES ($1,'commerce.sale.completed','1.0',$2,$3,'ledger-p17',
			$4,$1,$1,$1,$5,$5,$5,$6,'{}'::jsonb,'{}'::jsonb,repeat('a',64),convert_to('{}','UTF8'))`,
		eventID, tenantID, companyID, sourceSystem, at, status)
	if err != nil {
		t.Fatalf("insert status event %s: %v", eventID, err)
	}
}
