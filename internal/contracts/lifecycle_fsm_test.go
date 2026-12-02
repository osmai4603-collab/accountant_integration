package contracts

import (
	"errors"
	"testing"
)

func TestLifecycleTransitions(t *testing.T) {
	statuses := []EventStatus{
		StatusReceived,
		StatusAccepted,
		StatusRejected,
		StatusQueued,
		StatusProcessing,
		StatusSubmitted,
		StatusPosted,
		StatusRetryWait,
		StatusTerminalFailed,
		StatusEngineRejected,
		StatusReconciliationRequired,
		StatusNoFinancialImpact,
		StatusPartiallyPosted,
	}

	wantTransitions := map[EventStatus][]EventStatus{
		StatusReceived:               {StatusAccepted, StatusRejected},
		StatusAccepted:               {StatusQueued},
		StatusQueued:                 {StatusProcessing},
		StatusProcessing:             {StatusSubmitted, StatusRetryWait, StatusTerminalFailed, StatusNoFinancialImpact, StatusPartiallyPosted},
		StatusSubmitted:              {StatusPosted, StatusRetryWait, StatusTerminalFailed, StatusReconciliationRequired, StatusEngineRejected, StatusPartiallyPosted},
		StatusRetryWait:              {StatusProcessing, StatusTerminalFailed},
		StatusReconciliationRequired: {StatusPosted, StatusRetryWait, StatusTerminalFailed, StatusEngineRejected, StatusPartiallyPosted},
		StatusTerminalFailed:         {StatusQueued, StatusPosted},
		StatusEngineRejected:         {StatusQueued, StatusPosted},
		StatusPartiallyPosted:        {StatusPosted, StatusRetryWait, StatusTerminalFailed, StatusReconciliationRequired},
	}

	if len(knownEventStatuses) != len(statuses) {
		t.Fatalf("known status count = %d, want %d", len(knownEventStatuses), len(statuses))
	}

	for _, from := range statuses {
		for _, to := range statuses {
			name := string(from) + " -> " + string(to)
			t.Run(name, func(t *testing.T) {
				want := from == to || containsStatus(wantTransitions[from], to)
				if got := CanTransition(from, to); got != want {
					t.Fatalf("CanTransition(%q, %q) = %v, want %v", from, to, got, want)
				}
				err := ValidateTransition(from, to)
				if want && err != nil {
					t.Fatalf("ValidateTransition(%q, %q) returned error: %v", from, to, err)
				}
				if !want && !errors.Is(err, ErrInvalidEventTransition) {
					t.Fatalf("ValidateTransition(%q, %q) error = %v, want ErrInvalidEventTransition", from, to, err)
				}
			})
		}
	}
}

func TestLifecycleRejectsUnknownStatuses(t *testing.T) {
	for _, test := range []struct {
		name string
		from EventStatus
		to   EventStatus
	}{
		{name: "unknown source", from: EventStatus("NOT_A_STATUS"), to: StatusReceived},
		{name: "unknown destination", from: StatusReceived, to: EventStatus("NOT_A_STATUS")},
		{name: "unknown self transition", from: EventStatus("NOT_A_STATUS"), to: EventStatus("NOT_A_STATUS")},
	} {
		t.Run(test.name, func(t *testing.T) {
			if CanTransition(test.from, test.to) {
				t.Fatalf("CanTransition(%q, %q) = true, want false", test.from, test.to)
			}
			if err := ValidateTransition(test.from, test.to); !errors.Is(err, ErrUnknownEventStatus) {
				t.Fatalf("ValidateTransition(%q, %q) error = %v, want ErrUnknownEventStatus", test.from, test.to, err)
			}
		})
	}
}

func TestLifecycleTerminalStatuses(t *testing.T) {
	wantTerminal := map[EventStatus]bool{
		StatusReceived:               false,
		StatusAccepted:               false,
		StatusRejected:               true,
		StatusQueued:                 false,
		StatusProcessing:             false,
		StatusSubmitted:              false,
		StatusPosted:                 true,
		StatusRetryWait:              false,
		StatusTerminalFailed:         false,
		StatusEngineRejected:         false,
		StatusReconciliationRequired: false,
		StatusNoFinancialImpact:      true,
		StatusPartiallyPosted:        false,
	}

	for status, want := range wantTerminal {
		if got := IsTerminal(status); got != want {
			t.Errorf("IsTerminal(%q) = %v, want %v", status, got, want)
		}
	}
	if IsTerminal(EventStatus("NOT_A_STATUS")) {
		t.Error("IsTerminal(unknown) = true, want false")
	}
}

func TestUFISLifecycleStates(t *testing.T) {
	if !CanTransition(StatusProcessing, StatusNoFinancialImpact) {
		t.Fatal("PROCESSING -> NO_FINANCIAL_IMPACT must be allowed")
	}
	if !CanTransition(StatusProcessing, StatusPartiallyPosted) {
		t.Fatal("PROCESSING -> PARTIALLY_POSTED must be allowed")
	}
	if !CanTransition(StatusSubmitted, StatusPartiallyPosted) {
		t.Fatal("SUBMITTED -> PARTIALLY_POSTED must be allowed")
	}
	if !CanTransition(StatusPartiallyPosted, StatusPosted) {
		t.Fatal("PARTIALLY_POSTED -> POSTED must be allowed")
	}
	if !IsTerminal(StatusNoFinancialImpact) {
		t.Fatal("NO_FINANCIAL_IMPACT must be terminal")
	}
	if IsTerminal(StatusPartiallyPosted) {
		t.Fatal("PARTIALLY_POSTED must not be terminal")
	}
	if CanTransition(StatusNoFinancialImpact, StatusProcessing) {
		t.Fatal("NO_FINANCIAL_IMPACT must not leave its terminal state")
	}
	if CanTransition(StatusPartiallyPosted, StatusNoFinancialImpact) {
		t.Fatal("PARTIALLY_POSTED must not collapse into NO_FINANCIAL_IMPACT")
	}
}

func containsStatus(statuses []EventStatus, target EventStatus) bool {
	for _, status := range statuses {
		if status == target {
			return true
		}
	}
	return false
}
