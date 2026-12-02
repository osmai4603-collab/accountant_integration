package contracts

import (
	"errors"
	"fmt"
)

var (
	// ErrUnknownEventStatus indicates that a transition contains a status that
	// is not part of the published event lifecycle contract.
	ErrUnknownEventStatus = errors.New("unknown event status")
	// ErrInvalidEventTransition indicates that both statuses are known but the
	// requested transition is not allowed by the lifecycle contract.
	ErrInvalidEventTransition = errors.New("invalid event status transition")
)

// Keep this transition table synchronized with the status guard in
// migrations/000004_ufis_foundations_and_dictionaries.up.sql (which supersedes
// the guard in 000002/000003 after P5 is applied).
var allowedTransitions = map[EventStatus]map[EventStatus]struct{}{
	StatusReceived: {
		StatusAccepted: {},
		StatusRejected: {},
	},
	StatusAccepted: {
		StatusQueued: {},
	},
	StatusQueued: {
		StatusProcessing: {},
	},
	StatusProcessing: {
		StatusSubmitted:         {},
		StatusRetryWait:         {},
		StatusTerminalFailed:    {},
		StatusNoFinancialImpact: {},
		StatusPartiallyPosted:   {},
	},
	StatusSubmitted: {
		StatusPosted:                 {},
		StatusRetryWait:              {},
		StatusTerminalFailed:         {},
		StatusReconciliationRequired: {},
		StatusEngineRejected:         {},
		StatusPartiallyPosted:        {},
	},
	StatusRetryWait: {
		StatusProcessing:     {},
		StatusTerminalFailed: {},
	},
	StatusReconciliationRequired: {
		StatusPosted:          {},
		StatusRetryWait:       {},
		StatusTerminalFailed:  {},
		StatusEngineRejected:  {},
		StatusPartiallyPosted: {},
	},
	StatusTerminalFailed: {
		StatusQueued: {},
		StatusPosted: {},
	},
	StatusEngineRejected: {
		StatusQueued: {},
		StatusPosted: {},
	},
	StatusPartiallyPosted: {
		StatusPosted:                 {},
		StatusRetryWait:              {},
		StatusTerminalFailed:         {},
		StatusReconciliationRequired: {},
	},
}

var knownEventStatuses = map[EventStatus]struct{}{
	StatusReceived:               {},
	StatusAccepted:               {},
	StatusRejected:               {},
	StatusQueued:                 {},
	StatusProcessing:             {},
	StatusSubmitted:              {},
	StatusPosted:                 {},
	StatusRetryWait:              {},
	StatusTerminalFailed:         {},
	StatusEngineRejected:         {},
	StatusReconciliationRequired: {},
	StatusNoFinancialImpact:      {},
	StatusPartiallyPosted:        {},
}

// CanTransition reports whether moving from one known lifecycle status to
// another is allowed. Repeating a status is idempotent.
func CanTransition(from, to EventStatus) bool {
	if !isKnownEventStatus(from) || !isKnownEventStatus(to) {
		return false
	}
	if from == to {
		return true
	}
	_, ok := allowedTransitions[from][to]
	return ok
}

// ValidateTransition checks a proposed lifecycle transition and returns a
// distinguishable error for unknown statuses and disallowed transitions.
func ValidateTransition(from, to EventStatus) error {
	if !isKnownEventStatus(from) {
		return fmt.Errorf("%w: %q", ErrUnknownEventStatus, from)
	}
	if !isKnownEventStatus(to) {
		return fmt.Errorf("%w: %q", ErrUnknownEventStatus, to)
	}
	if from == to {
		return nil
	}
	if !CanTransition(from, to) {
		return fmt.Errorf("%w: %q -> %q", ErrInvalidEventTransition, from, to)
	}
	return nil
}

// IsTerminal reports whether a known status has no outgoing transition.
// POSTED, REJECTED, and NO_FINANCIAL_IMPACT are terminal; failed statuses may
// leave only through an explicit replay transition defined by the lifecycle
// contract. PARTIALLY_POSTED is deliberately not terminal under ADQ-07.
func IsTerminal(status EventStatus) bool {
	if !isKnownEventStatus(status) {
		return false
	}
	return len(allowedTransitions[status]) == 0
}

func isKnownEventStatus(status EventStatus) bool {
	_, ok := knownEventStatuses[status]
	return ok
}
