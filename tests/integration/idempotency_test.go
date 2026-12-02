package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/gateway"
	"github.com/osmai4603-collab/accountant_integration/tests/testsupport"
)

func TestIdempotency(t *testing.T) {
	fixture := testsupport.NewSaleFixture(t)
	runtime := fixture.NewRuntime(t)
	apiURL := testsupport.StartAPI(t, fixture, testsupport.DefaultSecret)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	key := "idem-p3-" + uuid.NewString()
	body := fixture.NewSaleBody(t, key, "sale-idem-"+uuid.NewString(), "123.45", uuid.Nil)
	post := func(payload []byte) (int, []byte, error) {
		return testsupport.PostSignedEvent(ctx, apiURL+"/v1/inbound/pos/events", testsupport.DefaultSecret, key, payload)
	}
	firstStatus, firstBody, err := post(body)
	if err != nil {
		t.Fatalf("first idempotent POST: %v", err)
	}
	firstID := requireAcceptedEvent(t, firstStatus, firstBody)

	const duplicateCount = 4
	type response struct {
		status int
		body   []byte
		err    error
	}
	responses := make(chan response, duplicateCount)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < duplicateCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			status, body, err := post(body)
			responses <- response{status: status, body: body, err: err}
		}()
	}
	close(start)
	wg.Wait()
	close(responses)
	for result := range responses {
		if result.err != nil {
			t.Fatalf("concurrent duplicate POST: %v", result.err)
		}
		if eventID := requireAcceptedEvent(t, result.status, result.body); eventID != firstID {
			t.Errorf("duplicate returned event ID %s, want original %s", eventID, firstID)
		}
	}

	var inboxCount int
	if err := fixture.Integration.QueryRow(ctx, `SELECT count(*) FROM inbox_events WHERE tenant_id=$1 AND source_system=$2 AND event_type='commerce.sale.completed' AND idempotency_key=$3`, fixture.TenantID, fixture.SourceSystem, key).Scan(&inboxCount); err != nil {
		t.Fatal(err)
	}
	if inboxCount != 1 {
		t.Fatalf("inbox row count for duplicate key = %d, want 1", inboxCount)
	}
	envelope, err := fixture.LoadEnvelope(ctx, firstID)
	if err != nil {
		t.Fatal(err)
	}
	command, err := runtime.CommandForEnvelope(ctx, envelope)
	if err != nil {
		t.Fatalf("map accepted event for engine idempotency retry: %v", err)
	}
	type engineResponse struct {
		result gateway.EngineResult
		err    error
	}
	engineResponses := make(chan engineResponse, duplicateCount)
	start = make(chan struct{})
	for i := 0; i < duplicateCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			result, err := runtime.Gateway.Submit(ctx, command)
			engineResponses <- engineResponse{result: result, err: err}
		}()
	}
	close(start)
	wg.Wait()
	close(engineResponses)
	var originalEntryID uuid.UUID
	for result := range engineResponses {
		if result.err != nil {
			t.Errorf("concurrent first engine submission: %v", result.err)
			continue
		}
		if result.result.Status != gateway.StatusPosted {
			t.Errorf("concurrent engine result = %+v, want POSTED", result.result)
			continue
		}
		entryID, err := uuid.Parse(result.result.EntryID)
		if err != nil {
			t.Errorf("parse engine entry ID %q: %v", result.result.EntryID, err)
			continue
		}
		if originalEntryID == uuid.Nil {
			originalEntryID = entryID
		} else if entryID != originalEntryID {
			t.Errorf("concurrent engine submission returned entry %s, want %s", entryID, originalEntryID)
		}
	}
	if originalEntryID == uuid.Nil {
		t.Fatal("concurrent engine submissions did not return a posted entry")
	}
	sequential, err := runtime.Gateway.Submit(ctx, command)
	if err != nil || sequential.Status != gateway.StatusPosted || sequential.EntryID != originalEntryID.String() {
		t.Fatalf("sequential engine idempotency retry = %+v, %v; want original posted entry %s", sequential, err, originalEntryID)
	}
	worked, err := runtime.NewProcessor(t, runtime.Gateway).ProcessOne(ctx)
	if err != nil || !worked {
		t.Fatalf("process accepted event: worked=%v err=%v", worked, err)
	}
	var lifecycleStatus string
	if err := fixture.Integration.QueryRow(ctx, `SELECT status FROM inbox_events WHERE event_id=$1`, firstID).Scan(&lifecycleStatus); err != nil {
		t.Fatal(err)
	}
	if lifecycleStatus != string(contracts.StatusPosted) {
		t.Fatalf("processed event status = %s, want POSTED", lifecycleStatus)
	}
	var recordedEntryID uuid.UUID
	if err := fixture.Integration.QueryRow(ctx, `SELECT engine_entry_id FROM engine_submissions WHERE event_id=$1 ORDER BY updated_at DESC LIMIT 1`, firstID).Scan(&recordedEntryID); err != nil {
		t.Fatal(err)
	}
	if recordedEntryID != originalEntryID {
		t.Fatalf("integration engine_entry_id = %s, want idempotent engine entry %s", recordedEntryID, originalEntryID)
	}

	conflictBody := withSaleAmount(t, body, "124.45")
	conflictStatus, conflictResponse, err := post(conflictBody)
	if err != nil {
		t.Fatalf("conflicting idempotency POST: %v", err)
	}
	if conflictStatus != http.StatusConflict {
		t.Fatalf("conflicting payload HTTP status = %d, want 409; body=%s", conflictStatus, conflictResponse)
	}
	var conflictError struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(conflictResponse, &conflictError); err != nil {
		t.Fatalf("decode conflict response: %v", err)
	}
	if conflictError.Error != "IDEMPOTENCY_PAYLOAD_MISMATCH" {
		t.Fatalf("conflict code = %q, want IDEMPOTENCY_PAYLOAD_MISMATCH", conflictError.Error)
	}
	if err := fixture.Integration.QueryRow(ctx, `SELECT count(*) FROM inbox_events WHERE tenant_id=$1 AND source_system=$2 AND event_type='commerce.sale.completed' AND idempotency_key=$3`, fixture.TenantID, fixture.SourceSystem, key).Scan(&inboxCount); err != nil {
		t.Fatal(err)
	}
	if inboxCount != 1 {
		t.Fatalf("inbox row count after conflicting payload = %d, want 1", inboxCount)
	}
	var engineEntryCount int
	if err := fixture.EnginePool.QueryRow(ctx, `SELECT count(*) FROM account_moves WHERE company_id=$1 AND ledger_id=$2`, fixture.CompanyID, fixture.LedgerID).Scan(&engineEntryCount); err != nil {
		t.Fatal(err)
	}
	if engineEntryCount != 1 {
		t.Fatalf("accountant_engine entries for idempotent sale = %d, want 1", engineEntryCount)
	}
}

func requireAcceptedEvent(t *testing.T, status int, body []byte) string {
	t.Helper()
	if status != http.StatusAccepted {
		t.Fatalf("idempotent POST status = %d, want 202; body=%s", status, body)
	}
	var accepted struct {
		EventID string `json:"event_id"`
		Status  string `json:"status"`
	}
	if err := json.Unmarshal(body, &accepted); err != nil {
		t.Fatalf("decode accepted event response: %v", err)
	}
	if accepted.EventID == "" || (accepted.Status != "accepted" && accepted.Status != "duplicate") {
		t.Fatalf("unexpected accepted event response: %+v", accepted)
	}
	return accepted.EventID
}

func withSaleAmount(t *testing.T, body []byte, amount string) []byte {
	t.Helper()
	var envelope map[string]any
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatal(err)
	}
	payload, ok := envelope["payload"].(map[string]any)
	if !ok {
		t.Fatal("sale payload missing")
	}
	lines, ok := payload["lines"].([]any)
	if !ok || len(lines) != 1 {
		t.Fatalf("sale lines = %#v, want one line", payload["lines"])
	}
	line, ok := lines[0].(map[string]any)
	if !ok {
		t.Fatalf("sale line = %#v", lines[0])
	}
	line["unit_price"] = amount
	line["net_amount"] = amount
	totals, ok := payload["totals"].(map[string]any)
	if !ok {
		t.Fatal("sale totals missing")
	}
	totals["subtotal"] = amount
	totals["total"] = amount
	changed, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	return changed
}
