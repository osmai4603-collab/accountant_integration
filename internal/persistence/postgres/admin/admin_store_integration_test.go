package admin

import (
	"context"
	"fmt"
	testutil "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/testutil"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/admin"
)

func insertAdminEvent(t *testing.T, pool *pgxpool.Pool, tenantID string, companyID uuid.UUID, eventID, status string, receivedAt time.Time) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO inbox_events (
			event_id, event_type, schema_version, tenant_id, company_id, ledger_id,
			source_system, source_event_id, correlation_id, idempotency_key,
			occurred_at, effective_at, received_at, status, raw_payload, envelope,
			payload_digest, raw_payload_bytes
		) VALUES ($1,'commerce.sale.completed','1.0',$2,$3,'ledger-p17','pos',$1,$1,$1,
			$4,$4,$4,$5,'{}'::jsonb,'{}'::jsonb,repeat('a',64),convert_to('{}','UTF8'))`,
		eventID, tenantID, companyID, receivedAt, status)
	if err != nil {
		t.Fatalf("insert admin event %s: %v", eventID, err)
	}
}

type adminEventFixture struct {
	id     string
	at     time.Time
	status string
}

func sortedAdminEventIDs(fixtures []adminEventFixture) []string {
	ordered := append([]adminEventFixture(nil), fixtures...)
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].at.Equal(ordered[j].at) {
			return ordered[i].id > ordered[j].id
		}
		return ordered[i].at.After(ordered[j].at)
	})
	ids := make([]string, 0, len(ordered))
	for _, fixture := range ordered {
		ids = append(ids, fixture.id)
	}
	return ids
}

func pageEventIDs(page admin.EventPage) []string {
	ids := make([]string, 0, len(page.Events))
	for _, event := range page.Events {
		ids = append(ids, event.EventID)
	}
	return ids
}

func assertEventIDs(t *testing.T, got, want []string, context string) {
	t.Helper()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("%s ids=%v; want %v", context, got, want)
	}
}

func TestAdminStoreCursorPaginationAndTimeFiltering(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	store, err := NewAdminStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	const tenantA, tenantB = "tenant-p17-a", "tenant-p17-b"
	companyA, companyB := uuid.New(), uuid.New()
	base := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

	fixtures := []adminEventFixture{
		{id: "event-0", at: base, status: "POSTED"},
		{id: "event-1", at: base.Add(time.Hour), status: "POSTED"},
		{id: "event-2", at: base.Add(2*time.Hour + 123456*time.Microsecond), status: "TERMINAL_FAILED"},
		{id: "event-3", at: base.Add(3*time.Hour + 654321*time.Microsecond), status: "POSTED"},
		{id: "event-4", at: base.Add(3*time.Hour + 654321*time.Microsecond), status: "POSTED"},
		{id: "event-5", at: base.Add(4*time.Hour + 999999*time.Microsecond), status: "POSTED"},
	}
	for _, fixture := range fixtures {
		insertAdminEvent(t, pool, tenantA, companyA, fixture.id, fixture.status, fixture.at)
	}
	for _, eventID := range []string{"company-b-event-1", "company-b-event-2"} {
		insertAdminEvent(t, pool, tenantA, companyB, eventID, "POSTED", base.Add(90*time.Minute))
	}
	insertAdminEvent(t, pool, tenantB, companyA, "other-tenant-event", "POSTED", base.Add(150*time.Minute))

	wantAll := sortedAdminEventIDs(fixtures)
	var got []string
	var cursor *admin.EventCursor
	for pages := 0; ; pages++ {
		if pages > len(fixtures)+1 {
			t.Fatalf("pagination did not terminate; collected=%v", got)
		}
		page, err := store.ListEvents(ctx, admin.EventQuery{
			TenantID: tenantA, CompanyID: companyA, Cursor: cursor, Limit: 2,
		})
		if err != nil {
			t.Fatalf("page %d: %v", pages, err)
		}
		if len(page.Events) == 0 {
			t.Fatalf("page %d returned no events", pages)
		}
		got = append(got, pageEventIDs(page)...)
		if page.NextCursor == nil {
			break
		}
		cursor = page.NextCursor
	}
	assertEventIDs(t, got, wantAll, "paginated")

	timePage, err := store.ListEvents(ctx, admin.EventQuery{
		TenantID: tenantA, CompanyID: companyA, Limit: 100,
		From: base.Add(time.Hour), To: base.Add(3 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	assertEventIDs(t, pageEventIDs(timePage), []string{"event-2", "event-1"}, "time filtered")

	statusPage, err := store.ListEvents(ctx, admin.EventQuery{
		TenantID: tenantA, CompanyID: companyA, Status: "POSTED", Limit: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	var postedFixtures []adminEventFixture
	for _, fixture := range fixtures {
		if fixture.status == "POSTED" {
			postedFixtures = append(postedFixtures, fixture)
		}
	}
	assertEventIDs(t, pageEventIDs(statusPage), sortedAdminEventIDs(postedFixtures), "status filtered")
	for _, event := range statusPage.Events {
		if event.Status != "POSTED" {
			t.Fatalf("status filter leaked %q from %s", event.Status, event.EventID)
		}
	}
}

func TestAdminStoreEnforcesTenantAndCompanyScopeWithCursor(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	store, err := NewAdminStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	const tenantA, tenantB = "tenant-p17-a", "tenant-p17-b"
	companyA, companyB := uuid.New(), uuid.New()
	base := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	for index := 0; index < 3; index++ {
		insertAdminEvent(t, pool, tenantA, companyA, fmt.Sprintf("a-%d", index), "POSTED", base.Add(time.Duration(index)*time.Hour))
		insertAdminEvent(t, pool, tenantA, companyB, fmt.Sprintf("b-%d", index), "POSTED", base.Add(time.Duration(index)*time.Hour))
	}
	insertAdminEvent(t, pool, tenantB, companyA, "c-0", "POSTED", base.Add(90*time.Minute))

	companyBPage, err := store.ListEvents(ctx, admin.EventQuery{TenantID: tenantA, CompanyID: companyB, Limit: 1})
	if err != nil || len(companyBPage.Events) != 1 || companyBPage.NextCursor == nil {
		t.Fatalf("company B first page=%#v err=%v", companyBPage, err)
	}
	if !strings.HasPrefix(companyBPage.Events[0].EventID, "b-") {
		t.Fatalf("company B page leaked %q", companyBPage.Events[0].EventID)
	}

	companyAPage, err := store.ListEvents(ctx, admin.EventQuery{
		TenantID: tenantA, CompanyID: companyA, Limit: 100, Cursor: companyBPage.NextCursor,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(companyAPage.Events) != 3 {
		t.Fatalf("company A query with foreign cursor returned %d events; want 3", len(companyAPage.Events))
	}
	for _, event := range companyAPage.Events {
		if !strings.HasPrefix(event.EventID, "a-") {
			t.Fatalf("company A query with foreign cursor leaked %q", event.EventID)
		}
	}

	tenantBPage, err := store.ListEvents(ctx, admin.EventQuery{TenantID: tenantB, CompanyID: companyA, Limit: 100})
	if err != nil || len(tenantBPage.Events) != 1 || tenantBPage.Events[0].EventID != "c-0" {
		t.Fatalf("tenant B page=%#v err=%v", tenantBPage, err)
	}

	for _, invalid := range []admin.EventQuery{
		{TenantID: "", CompanyID: companyA},
		{TenantID: tenantA, CompanyID: uuid.Nil},
	} {
		if _, err := store.ListEvents(ctx, invalid); err == nil {
			t.Fatalf("ListEvents(%#v) succeeded; want scope error", invalid)
		}
	}
}

func applyP19PaginationIndexMigration(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	upSQL, err := os.ReadFile(filepath.Join("../../../../migrations", "000013_p19_inbox_events_pagination_index.up.sql"))
	if err != nil {
		t.Fatalf("read 000013 up migration: %v", err)
	}
	if _, err := pool.Exec(context.Background(), string(upSQL)); err != nil {
		t.Fatalf("apply 000013 up migration: %v", err)
	}
}

func TestP19InboxEventsPaginationIndexMigrationRollsBackAndReappliesCleanly(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	ctx := context.Background()

	upSQL, err := os.ReadFile(filepath.Join("../../../../migrations", "000013_p19_inbox_events_pagination_index.up.sql"))
	if err != nil {
		t.Fatalf("read 000013 up migration: %v", err)
	}
	downSQL, err := os.ReadFile(filepath.Join("../../../../migrations", "000013_p19_inbox_events_pagination_index.down.sql"))
	if err != nil {
		t.Fatalf("read 000013 down migration: %v", err)
	}

	indexExists := func() bool {
		var exists bool
		err := pool.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM pg_indexes
				WHERE schemaname = current_schema()
				  AND tablename = 'inbox_events'
				  AND indexname = 'idx_inbox_events_tenant_company_received_event'
			)`).Scan(&exists)
		if err != nil {
			t.Fatalf("check index existence: %v", err)
		}
		return exists
	}

	if _, err := pool.Exec(ctx, string(upSQL)); err != nil {
		t.Fatalf("apply 000013 up migration: %v", err)
	}
	if !indexExists() {
		t.Fatalf("expected idx_inbox_events_tenant_company_received_event to exist after up migration")
	}
	// Verify idempotency (IF NOT EXISTS).
	if _, err := pool.Exec(ctx, string(upSQL)); err != nil {
		t.Fatalf("re-apply 000013 up migration: %v", err)
	}

	if _, err := pool.Exec(ctx, string(downSQL)); err != nil {
		t.Fatalf("rollback 000013 down migration: %v", err)
	}
	if indexExists() {
		t.Fatalf("expected idx_inbox_events_tenant_company_received_event to be dropped after down migration")
	}
	// Verify idempotency (IF EXISTS).
	if _, err := pool.Exec(ctx, string(downSQL)); err != nil {
		t.Fatalf("re-run 000013 down migration: %v", err)
	}

	if _, err := pool.Exec(ctx, string(upSQL)); err != nil {
		t.Fatalf("reapply 000013 up migration: %v", err)
	}
	if !indexExists() {
		t.Fatalf("expected idx_inbox_events_tenant_company_received_event to exist after reapplying up migration")
	}
}

func TestAdminStoreListEventsUsesPaginationIndex(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	applyP19PaginationIndexMigration(t, pool)
	ctx := context.Background()

	const tenantA, tenantB = "tenant-p19-a", "tenant-p19-b"
	companyA, companyB := uuid.New(), uuid.New()
	base := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

	for i := 0; i < 50; i++ {
		insertAdminEvent(t, pool, tenantA, companyA, fmt.Sprintf("evt-a-%03d", i), "POSTED", base.Add(time.Duration(i)*time.Minute))
	}
	for i := 0; i < 10; i++ {
		insertAdminEvent(t, pool, tenantB, companyB, fmt.Sprintf("evt-b-%03d", i), "POSTED", base.Add(time.Duration(i)*time.Minute))
	}
	if _, err := pool.Exec(ctx, `ANALYZE inbox_events`); err != nil {
		t.Fatalf("analyze inbox_events: %v", err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SET LOCAL enable_seqscan = off`); err != nil {
		t.Fatalf("disable seqscan: %v", err)
	}

	cursorAt := base.Add(40 * time.Minute)
	cursorID := "evt-a-040"
	rows, err := tx.Query(ctx, `
		EXPLAIN
		SELECT event_id, event_type, status, correlation_id, received_at
		FROM inbox_events
		WHERE tenant_id=$1 AND company_id=$2
		  AND ($3='' OR status=$3)
		  AND ($4::timestamptz IS NULL OR received_at >= $4)
		  AND ($5::timestamptz IS NULL OR received_at < $5)
		  AND ($6::timestamptz IS NULL OR (received_at, event_id) < ($6::timestamptz, $7::text))
		ORDER BY received_at DESC, event_id DESC
		LIMIT $8`,
		tenantA, companyA, "", nil, nil, cursorAt, cursorID, 11)
	if err != nil {
		t.Fatalf("explain ListEvents query: %v", err)
	}
	defer rows.Close()

	var planLines []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatalf("scan explain line: %v", err)
		}
		planLines = append(planLines, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate explain lines: %v", err)
	}

	plan := strings.Join(planLines, "\n")
	t.Logf("EXPLAIN plan:\n%s", plan)

	if !strings.Contains(plan, "idx_inbox_events_tenant_company_received_event") {
		t.Fatalf("expected EXPLAIN plan to use idx_inbox_events_tenant_company_received_event, got:\n%s", plan)
	}
	if !strings.Contains(plan, "Index Scan") && !strings.Contains(plan, "Index Only Scan") {
		t.Fatalf("expected EXPLAIN plan to use Index Scan or Index Only Scan, got:\n%s", plan)
	}
}
