package reconciliation

import (
	"strings"

	"github.com/shopspring/decimal"
)

func postedChildMatches(child DerivedRecord) bool {
	if !child.Amount.Equal(child.EngineAmount) && child.EngineAmountPresent {
		return false
	}
	if child.Currency == "" || child.EngineCurrency != "" && child.Currency != child.EngineCurrency {
		return false
	}
	if len(child.PostingLines) < 2 {
		return false
	}
	transactionDebit, transactionCredit := decimal.Zero, decimal.Zero
	functionalDebit, functionalCredit := decimal.Zero, decimal.Zero
	var dimensions [5]*string
	dimensionsSet := false
	accounts := make(map[string]struct{}, len(child.PostingLines))
	for _, line := range child.PostingLines {
		if strings.TrimSpace(line.AccountID) == "" || line.TransactionCurrency != child.Currency ||
			!line.TransactionAmount.IsPositive() {
			return false
		}
		if !line.ExchangeRate.IsZero() && (line.ExchangeRate.IsNegative() || line.TransactionCurrency == "" ||
			(line.FunctionalCurrency != "" && strings.TrimSpace(line.ExchangeRateSource) == "")) {
			return false
		}
		accounts[line.AccountID] = struct{}{}
		switch {
		case line.FunctionalDebit.IsPositive() && line.FunctionalCredit.IsZero():
			transactionDebit = transactionDebit.Add(line.TransactionAmount)
			functionalDebit = functionalDebit.Add(line.FunctionalDebit)
		case line.FunctionalCredit.IsPositive() && line.FunctionalDebit.IsZero():
			transactionCredit = transactionCredit.Add(line.TransactionAmount)
			functionalCredit = functionalCredit.Add(line.FunctionalCredit)
		default:
			return false
		}
		current := [5]*string{line.PartnerID, line.CostCenterID, line.ProjectID, line.SegmentID, line.BusinessUnitID}
		if !dimensionsSet {
			dimensions, dimensionsSet = current, true
		} else if !sameDimensions(dimensions, current) {
			return false
		}
	}
	return len(accounts) > 1 &&
		transactionDebit.Equal(child.Amount.Abs()) && transactionCredit.Equal(child.Amount.Abs()) &&
		functionalDebit.Equal(functionalCredit)
}

func sameDimensions(a, b [5]*string) bool {
	for i := range a {
		if (a[i] == nil) != (b[i] == nil) {
			return false
		}
		if a[i] != nil && *a[i] != *b[i] {
			return false
		}
	}
	return true
}
