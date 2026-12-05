package port

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestEngineCommandReadsPreviouslyStoredUFISJSON(t *testing.T) {
	const companyID = "9c99a3b8-d9fd-48a5-b954-1d0957ac856c"
	const accountID = "9c99a3b8-d9fd-48a5-b954-1d0957ac856d"
	payload := []byte(`{
		"EventID":"event-legacy",
		"EventType":"commerce.sale.completed",
		"ActorID":"worker",
		"TenantID":"tenant",
		"CompanyID":"` + companyID + `",
		"LedgerID":"primary",
		"JournalID":"9c99a3b8-d9fd-48a5-b954-1d0957ac856e",
		"SourceSystem":"pos",
		"CorrelationID":"correlation",
		"IdempotencyKey":"legacy-key",
		"EffectiveAt":"2026-06-15T12:00:00Z",
		"PostingAt":"2026-06-15T12:05:00Z",
		"Description":"sale",
		"TransactionCurrency":"USD",
		"ExchangeRate":3.75,
		"ExchangeRateSource":"daily-rate",
		"RateTimestamp":"2026-06-15T11:00:00Z",
		"FunctionalCurrency":"SAR",
		"Lines":[{
			"AccountID":"` + accountID + `",
			"PartnerID":null,
			"CostCenterID":null,
			"ProjectID":null,
			"SegmentID":null,
			"BusinessUnitID":null,
			"TransactionAmount":100.5,
			"TransactionCurrency":"USD",
			"ExchangeRate":3.75,
			"FunctionalCurrency":"SAR",
			"FunctionalDebit":376.875,
			"FunctionalCredit":0
		}]
	}`)

	var command EngineCommand
	if err := json.Unmarshal(payload, &command); err != nil {
		t.Fatalf("unmarshal previously stored command: %v", err)
	}
	if command.EventID != "event-legacy" || command.IdempotencyKey != "legacy-key" ||
		command.CompanyID != uuid.MustParse(companyID) || len(command.Lines) != 1 {
		t.Fatalf("decoded command identity = %+v", command)
	}
	line := command.Lines[0]
	if line.AccountID != uuid.MustParse(accountID) ||
		!line.TransactionAmount.Equal(decimal.RequireFromString("100.5")) ||
		!line.ExchangeRate.Equal(decimal.RequireFromString("3.75")) ||
		!line.FunctionalDebit.Equal(decimal.RequireFromString("376.875")) {
		t.Fatalf("decoded command line = %+v", line)
	}
}
