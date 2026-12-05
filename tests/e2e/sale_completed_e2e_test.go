package e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accountant_integration/tests/testsupport"
)

func TestSaleCompletedE2E(t *testing.T) {
	fixture := testsupport.NewSaleFixture(t)
	apiURL := testsupport.StartAPI(t, fixture, testsupport.DefaultSecret)
	testsupport.StartWorker(t, fixture)

	const amount = "123.45"
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	key := "p3-e2e-" + uuid.NewString()
	body := fixture.NewSaleBody(t, key, "sale-e2e-"+uuid.NewString(), amount, uuid.Nil)
	statusCode, responseBody, err := testsupport.PostSignedEvent(ctx, apiURL+"/v1/inbound/pos/events", testsupport.DefaultSecret, key, body)
	if err != nil {
		t.Fatalf("POST signed sale event: %v", err)
	}
	if statusCode != 202 {
		t.Fatalf("POST status = %d, want 202; body=%s", statusCode, responseBody)
	}
	var accepted struct {
		EventID string `json:"event_id"`
		Status  string `json:"status"`
	}
	if err := json.Unmarshal(responseBody, &accepted); err != nil {
		t.Fatalf("decode accepted response: %v", err)
	}
	if accepted.EventID == "" || accepted.Status != "accepted" {
		t.Fatalf("unexpected acceptance response: %+v", accepted)
	}

	deadline := time.Now().Add(20 * time.Second)
	var inboxStatus string
	for time.Now().Before(deadline) {
		err := fixture.Integration.QueryRow(ctx, `SELECT status FROM inbox_events WHERE event_id=$1`, accepted.EventID).Scan(&inboxStatus)
		if err == nil && inboxStatus == "POSTED" {
			break
		}
		if err != nil && err != pgx.ErrNoRows {
			t.Fatalf("read inbox status: %v", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if inboxStatus != "POSTED" {
		t.Fatalf("inbox status = %q after worker run; want POSTED", inboxStatus)
	}

	var engineEntryID uuid.UUID
	var submissionStatus string
	if err := fixture.Integration.QueryRow(ctx, `SELECT engine_entry_id,status FROM engine_submissions WHERE event_id=$1 ORDER BY updated_at DESC LIMIT 1`, accepted.EventID).Scan(&engineEntryID, &submissionStatus); err != nil {
		t.Fatalf("read engine submission: %v", err)
	}
	if engineEntryID == uuid.Nil || submissionStatus != "POSTED" {
		t.Fatalf("engine submission id=%s status=%s; want a posted entry", engineEntryID, submissionStatus)
	}
	var entryStatus string
	if err := fixture.EnginePool.QueryRow(ctx, `SELECT status FROM account_moves WHERE id=$1`, engineEntryID).Scan(&entryStatus); err != nil {
		t.Fatalf("read posted accountant_engine entry: %v", err)
	}
	if entryStatus != "posted" {
		t.Fatalf("accountant_engine entry status = %q, want posted", entryStatus)
	}

	rows, err := fixture.EnginePool.Query(ctx, `SELECT transaction_amount_minor,functional_debit_minor,functional_credit_minor,transaction_currency,line_data FROM account_move_lines WHERE move_id=$1 ORDER BY line_id`, engineEntryID)
	if err != nil {
		t.Fatalf("read posted journal lines: %v", err)
	}
	defer rows.Close()
	const wantMinor int64 = 12345
	var lineCount int
	var debitTotal, creditTotal int64
	for rows.Next() {
		var transactionMinor, debitMinor, creditMinor int64
		var currency string
		var lineData []byte
		if err := rows.Scan(&transactionMinor, &debitMinor, &creditMinor, &currency, &lineData); err != nil {
			t.Fatalf("scan posted journal line: %v", err)
		}
		lineCount++
		debitTotal += debitMinor
		creditTotal += creditMinor
		if currency != "SAR" || (transactionMinor != wantMinor && transactionMinor != -wantMinor) {
			t.Errorf("journal line amount/currency = %d/%s, want ±%d/SAR", transactionMinor, currency, wantMinor)
		}
		var snapshot map[string]json.RawMessage
		if err := json.Unmarshal(lineData, &snapshot); err != nil {
			t.Fatalf("decode journal line snapshot: %v", err)
		}
		wantCostCenter, err := json.Marshal(types.CostCenterID(fixture.CostCenterID))
		if err != nil {
			t.Fatal(err)
		}
		var gotCostCenterBytes, wantCostCenterBytes []uint8
		if err := json.Unmarshal(snapshot["CostCenterID"], &gotCostCenterBytes); err != nil {
			t.Fatalf("decode journal line cost center snapshot: %v", err)
		}
		if err := json.Unmarshal(wantCostCenter, &wantCostCenterBytes); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(gotCostCenterBytes, wantCostCenterBytes) {
			t.Errorf("journal line cost center snapshot differs from the configured crosswalk")
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate posted journal lines: %v", err)
	}
	if lineCount != 2 || debitTotal != wantMinor || creditTotal != wantMinor {
		t.Fatalf("posted journal has lines=%d debit_minor=%d credit_minor=%d; want 2/%d/%d", lineCount, debitTotal, creditTotal, wantMinor, wantMinor)
	}
	var storedRaw []byte
	if err := fixture.Integration.QueryRow(ctx, `SELECT raw_payload_bytes FROM inbox_events WHERE event_id=$1`, accepted.EventID).Scan(&storedRaw); err != nil {
		t.Fatal(err)
	}
	if string(storedRaw) != string(body) {
		t.Fatal("inbox raw payload bytes differ from the signed request")
	}
}
