package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/gateway"
	"github.com/osmai4603-collab/accountant_integration/tests/testsupport"
)

func TestTenantIsolationAndAmbiguousOutcome(t *testing.T) {
	fixture := testsupport.NewSaleFixture(t)
	runtime := fixture.NewRuntime(t)
	apiURL := testsupport.StartAPI(t, fixture, testsupport.DefaultSecret)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	unauthorizedCompany := uuid.New()
	unauthorizedKey := "bola-p3-" + uuid.NewString()
	unauthorizedBody := fixture.NewSaleBody(t, unauthorizedKey, "sale-bola-"+uuid.NewString(), "50.00", unauthorizedCompany)
	statusCode, responseBody, err := testsupport.PostSignedEvent(ctx, apiURL+"/v1/inbound/pos/events", testsupport.DefaultSecret, unauthorizedKey, unauthorizedBody)
	if err != nil {
		t.Fatalf("POST unauthorized company event: %v", err)
	}
	unauthorizedEventID := requireP3AcceptedEvent(t, statusCode, responseBody)
	worked, err := runtime.NewProcessor(t, runtime.Gateway).ProcessOne(ctx)
	if err != nil || !worked {
		t.Fatalf("process unauthorized company event: worked=%v err=%v", worked, err)
	}
	var unauthorizedStatus string
	if err := fixture.Integration.QueryRow(ctx, `SELECT status FROM inbox_events WHERE event_id=$1`, unauthorizedEventID).Scan(&unauthorizedStatus); err != nil {
		t.Fatal(err)
	}
	if unauthorizedStatus != "TERMINAL_FAILED" {
		t.Fatalf("unauthorized company event status = %s, want TERMINAL_FAILED", unauthorizedStatus)
	}
	var failureMessage string
	if err := fixture.Integration.QueryRow(ctx, `SELECT COALESCE(error_message,'') FROM event_processing_attempts WHERE event_id=$1 ORDER BY started_at DESC LIMIT 1`, unauthorizedEventID).Scan(&failureMessage); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(failureMessage, "UNAUTHORIZED_SOURCE_BINDING") {
		t.Fatalf("unauthorized company failure = %q, want UNAUTHORIZED_SOURCE_BINDING", failureMessage)
	}
	var unauthorizedSubmissions int
	if err := fixture.Integration.QueryRow(ctx, `SELECT count(*) FROM engine_submissions WHERE event_id=$1`, unauthorizedEventID).Scan(&unauthorizedSubmissions); err != nil {
		t.Fatal(err)
	}
	var unauthorizedEntries int
	if err := fixture.EnginePool.QueryRow(ctx, `SELECT count(*) FROM account_moves WHERE company_id=$1`, unauthorizedCompany).Scan(&unauthorizedEntries); err != nil {
		t.Fatal(err)
	}
	if unauthorizedSubmissions != 0 || unauthorizedEntries != 0 {
		t.Fatalf("unauthorized company reached engine: submissions=%d entries=%d", unauthorizedSubmissions, unauthorizedEntries)
	}

	ambiguousKey := "ambiguous-p3-" + uuid.NewString()
	ambiguousBody := fixture.NewSaleBody(t, ambiguousKey, "sale-ambiguous-"+uuid.NewString(), "77.25", uuid.Nil)
	statusCode, responseBody, err = testsupport.PostSignedEvent(ctx, apiURL+"/v1/inbound/pos/events", testsupport.DefaultSecret, ambiguousKey, ambiguousBody)
	if err != nil {
		t.Fatalf("POST ambiguous outcome event: %v", err)
	}
	ambiguousEventID := requireP3AcceptedEvent(t, statusCode, responseBody)
	ambiguousGateway := &outcomeLostGateway{delegate: runtime.Gateway, pool: fixture.Integration, eventID: ambiguousEventID}
	worked, err = runtime.NewProcessor(t, ambiguousGateway).ProcessOne(ctx)
	if err != nil || !worked {
		t.Fatalf("process event with lost Submit response: worked=%v err=%v", worked, err)
	}
	if ambiguousGateway.submits.Load() != 1 || ambiguousGateway.lookups.Load() != 1 || !ambiguousGateway.sawReconciliation.Load() {
		t.Fatalf("ambiguous recovery calls: submits=%d GetStatus=%d observed_reconciliation=%v; want 1/1/true",
			ambiguousGateway.submits.Load(), ambiguousGateway.lookups.Load(), ambiguousGateway.sawReconciliation.Load())
	}
	var ambiguousStatus string
	if err := fixture.Integration.QueryRow(ctx, `SELECT status FROM inbox_events WHERE event_id=$1`, ambiguousEventID).Scan(&ambiguousStatus); err != nil {
		t.Fatal(err)
	}
	if ambiguousStatus != "POSTED" {
		t.Fatalf("ambiguous event status after GetStatus = %s, want POSTED", ambiguousStatus)
	}
	var reconciliationSteps int
	if err := fixture.Integration.QueryRow(ctx, `SELECT count(*) FROM event_processing_attempts WHERE event_id=$1 AND outcome='RECONCILIATION_REQUIRED'`, ambiguousEventID).Scan(&reconciliationSteps); err != nil {
		t.Fatal(err)
	}
	if reconciliationSteps != 1 {
		t.Fatalf("persisted RECONCILIATION_REQUIRED steps = %d, want 1", reconciliationSteps)
	}
	var engineEntryID uuid.UUID
	if err := fixture.Integration.QueryRow(ctx, `SELECT engine_entry_id FROM engine_submissions WHERE event_id=$1 ORDER BY updated_at DESC LIMIT 1`, ambiguousEventID).Scan(&engineEntryID); err != nil {
		t.Fatal(err)
	}
	var entryCount int
	if err := fixture.EnginePool.QueryRow(ctx, `SELECT count(*) FROM account_moves WHERE id=$1`, engineEntryID).Scan(&entryCount); err != nil {
		t.Fatal(err)
	}
	if engineEntryID == uuid.Nil || entryCount != 1 {
		t.Fatalf("ambiguous outcome engine entry=%s count=%d; want one confirmed entry", engineEntryID, entryCount)
	}
}

type outcomeLostGateway struct {
	delegate          gateway.EngineGateway
	pool              *pgxpool.Pool
	eventID           string
	submits           atomic.Int32
	lookups           atomic.Int32
	sawReconciliation atomic.Bool
}

func (g *outcomeLostGateway) Submit(ctx context.Context, command gateway.EngineCommand) (gateway.EngineResult, error) {
	g.submits.Add(1)
	_, err := g.delegate.Submit(ctx, command)
	if err != nil {
		return gateway.EngineResult{}, err
	}
	return gateway.EngineResult{}, context.DeadlineExceeded
}

func (g *outcomeLostGateway) GetStatus(ctx context.Context, companyID uuid.UUID, sourceSystem, idempotencyKey string) (gateway.EngineResult, error) {
	g.lookups.Add(1)
	var status string
	if err := g.pool.QueryRow(ctx, `SELECT status FROM inbox_events WHERE event_id=$1`, g.eventID).Scan(&status); err != nil {
		return gateway.EngineResult{}, err
	}
	if status != "RECONCILIATION_REQUIRED" {
		return gateway.EngineResult{}, fmt.Errorf("GetStatus called before ambiguous state persisted: status=%s", status)
	}
	g.sawReconciliation.Store(true)
	return g.delegate.GetStatus(ctx, companyID, sourceSystem, idempotencyKey)
}

func (g *outcomeLostGateway) HealthCheck(ctx context.Context) error {
	return g.delegate.HealthCheck(ctx)
}

func requireP3AcceptedEvent(t *testing.T, status int, body []byte) string {
	t.Helper()
	if status != http.StatusAccepted {
		t.Fatalf("signed event HTTP status = %d, want 202; body=%s", status, body)
	}
	var accepted struct {
		EventID string `json:"event_id"`
		Status  string `json:"status"`
	}
	if err := json.Unmarshal(body, &accepted); err != nil {
		t.Fatalf("decode accepted event: %v", err)
	}
	if accepted.EventID == "" || accepted.Status != "accepted" {
		t.Fatalf("unexpected acceptance response: %+v", accepted)
	}
	return accepted.EventID
}
