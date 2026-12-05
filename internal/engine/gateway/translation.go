package gateway

import (
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
	"github.com/shopspring/decimal"
)

func postedEntryAmount(entry journal.JournalEntry) decimal.Decimal {
	amount, _ := entryTotals(entry)
	return amount
}

func postedEntryCurrency(entry journal.JournalEntry) string {
	_, currency := entryTotals(entry)
	return currency
}

func entryTotals(entry journal.JournalEntry) (decimal.Decimal, string) {
	debitSide := false
	for _, line := range entry.Lines {
		if line.FunctionalDebit.Amount().IsPositive() {
			debitSide = true
			break
		}
	}
	var amount decimal.Decimal
	currency := ""
	for _, line := range entry.Lines {
		include := line.FunctionalDebit.Amount().IsPositive()
		if !debitSide {
			include = line.FunctionalCredit.Amount().IsPositive()
		}
		if !include {
			continue
		}
		lineCurrency := strings.TrimSpace(line.TransactionCurrency)
		if lineCurrency == "" {
			lineCurrency = line.TransactionAmount.Currency()
		}
		if currency != "" && lineCurrency != currency {
			return decimal.Zero, "MULTI"
		}
		currency = lineCurrency
		amount = amount.Add(line.TransactionAmount.Amount())
	}
	if currency == "" {
		currency = strings.TrimSpace(entry.TransactionCurrency)
	}
	return amount, currency
}

func validateCommand(cmd port.EngineCommand) error {
	if strings.TrimSpace(cmd.EventID) == "" {
		return errors.New("gateway: event_id is required")
	}
	if strings.TrimSpace(cmd.EventType) == "" {
		return errors.New("gateway: event_type is required")
	}
	if cmd.CompanyID == uuid.Nil {
		return errors.New("gateway: company_id is required")
	}
	if strings.TrimSpace(cmd.IdempotencyKey) == "" {
		return errors.New("gateway: idempotency_key is required")
	}
	if strings.TrimSpace(cmd.ActorID) == "" {
		return errors.New("gateway: actor_id is required")
	}
	if len(cmd.Lines) == 0 {
		return errors.New("gateway: at least one journal line is required")
	}
	return nil
}

func buildJournalDraft(cmd port.EngineCommand, companyID types.CompanyID) (journal.JournalEntry, error) {
	postingAt := cmd.PostingAt
	if postingAt.IsZero() {
		postingAt = cmd.EffectiveAt
	}
	entryIdentity := strings.Join([]string{
		strings.TrimSpace(cmd.LedgerID), strings.TrimSpace(cmd.SourceSystem),
		strings.TrimSpace(cmd.IdempotencyKey), strings.TrimSpace(cmd.EventID),
	}, "\x00")
	entryID := uuid.NewSHA1(uuid.UUID(companyID), []byte("accountant-integration:entry:"+entryIdentity))
	lines := make([]journal.EntryLine, 0, len(cmd.Lines))
	for i, l := range cmd.Lines {
		curr := strings.TrimSpace(l.TransactionCurrency)
		if curr == "" {
			curr = cmd.TransactionCurrency
		}
		functionalCurr := strings.TrimSpace(l.FunctionalCurrency)
		if functionalCurr == "" {
			functionalCurr = strings.TrimSpace(cmd.FunctionalCurrency)
		}
		if functionalCurr == "" {
			functionalCurr = curr
		}
		rate := l.ExchangeRate
		if rate.IsZero() {
			rate = cmd.ExchangeRate
		}
		if rate.IsZero() {
			rate = decimal.NewFromInt(1)
		}
		txAmount, err := types.NewMoney(l.TransactionAmount, curr)
		if err != nil {
			return journal.JournalEntry{}, fmt.Errorf("gateway: line %d transaction amount: %w", i, err)
		}
		funcDebit, err := types.NewMoney(l.FunctionalDebit, functionalCurr)
		if err != nil {
			return journal.JournalEntry{}, fmt.Errorf("gateway: line %d functional debit: %w", i, err)
		}
		funcCredit, err := types.NewMoney(l.FunctionalCredit, functionalCurr)
		if err != nil {
			return journal.JournalEntry{}, fmt.Errorf("gateway: line %d functional credit: %w", i, err)
		}
		lines = append(lines, journal.EntryLine{
			ID:                  types.JournalEntryLineID(uuid.NewSHA1(entryID, []byte(fmt.Sprintf("line:%d", i)))),
			AccountID:           types.AccountID(l.AccountID),
			PartnerID:           toID[types.PartnerID](l.PartnerID),
			CostCenterID:        toID[types.CostCenterID](l.CostCenterID),
			ProjectID:           toID[types.ProjectID](l.ProjectID),
			SegmentID:           toID[types.SegmentID](l.SegmentID),
			BusinessUnitID:      toID[types.BusinessUnitID](l.BusinessUnitID),
			TransactionAmount:   txAmount,
			TransactionCurrency: curr,
			ExchangeRate:        rate,
			FunctionalDebit:     funcDebit,
			FunctionalCredit:    funcCredit,
		})
	}

	return journal.JournalEntry{
		ID:                  types.JournalEntryID(entryID),
		CompanyID:           companyID,
		JournalID:           types.JournalID(cmd.JournalID),
		Status:              journal.EntryDraft,
		Classification:      journal.EntryClassRegular,
		EffectiveDate:       cmd.EffectiveAt,
		PostingDate:         postingAt,
		Description:         cmd.Description,
		SourceModule:        cmd.EventType,
		ReferenceID:         cmd.EventID,
		TransactionCurrency: cmd.TransactionCurrency,
		ExchangeRate:        cmd.ExchangeRate,
		Lines:               lines,
	}, nil
}

func toID[T ~[16]byte](in *uuid.UUID) *T {
	if in == nil {
		return nil
	}
	val := T(*in)
	return &val
}
