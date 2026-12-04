package main

import (
	"encoding/json"
	"testing"
)

func TestApplyLedgerIDUsesValidatedDefaultLedger(t *testing.T) {
	raw := json.RawMessage(`{"tenant_id":"tenant","ledger_id":"","payload":{}}`)
	body, err := applyLedgerID(raw, "ledger-allowed")
	if err != nil {
		t.Fatal(err)
	}
	var event map[string]any
	if err := json.Unmarshal(body, &event); err != nil {
		t.Fatal(err)
	}
	if event["ledger_id"] != "ledger-allowed" {
		t.Fatalf("ledger_id=%v, want explicit allowed default", event["ledger_id"])
	}
}

func TestApplyLedgerIDRejectsNonObjectEvents(t *testing.T) {
	if _, err := applyLedgerID(json.RawMessage(`[]`), "ledger-allowed"); err == nil {
		t.Fatal("applyLedgerID() accepted a non-object event")
	}
}
