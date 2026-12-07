package mapping

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestValidateJournalTemplateAcceptsExecutionShapes(t *testing.T) {
	single := mustJSON(t, map[string]any{
		"journal_id":        uuid.NewString(),
		"debit_account_id":  uuid.NewString(),
		"credit_account_id": uuid.NewString(),
	})
	if err := ValidateJournalTemplate(single); err != nil {
		t.Fatalf("single template rejected: %v", err)
	}

	multi := mustJSON(t, map[string]any{"journal_drafts": []any{
		map[string]any{"key": "north", "journal_id": uuid.NewString(), "debit_account_id": uuid.NewString(), "credit_account_id": uuid.NewString(), "amount_ratio": "0.60"},
		map[string]any{"key": "south", "journal_id": uuid.NewString(), "debit_account_id": uuid.NewString(), "credit_account_id": uuid.NewString(), "amount_ratio": "0.40"},
	}})
	if err := ValidateJournalTemplate(multi); err != nil {
		t.Fatalf("multi template rejected: %v", err)
	}
}

func TestValidateJournalTemplateRejectsExecutionDrift(t *testing.T) {
	cases := map[string]json.RawMessage{
		"not object":         json.RawMessage(`[]`),
		"missing accounts":   json.RawMessage(`{"journal_id":"` + uuid.NewString() + `"}`),
		"unknown field":      json.RawMessage(`{"lines":[]}`),
		"rule field":         json.RawMessage(`{"journal_id":"` + uuid.NewString() + `","eligibility_predicate":{}}`),
		"recognition field":  json.RawMessage(`{"journal_id":"` + uuid.NewString() + `","recognition_basis":"IFRS_15"}`),
		"short split ratios": json.RawMessage(`{"journal_drafts":[{"key":"a","journal_id":"` + uuid.NewString() + `","debit_account_id":"` + uuid.NewString() + `","credit_account_id":"` + uuid.NewString() + `","amount_ratio":"0.6"}]}`),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if err := ValidateJournalTemplate(raw); !errors.Is(err, ErrInvalidMapping) {
				t.Fatalf("error = %v, want ErrInvalidMapping", err)
			}
		})
	}
}

func TestValidateJournalTemplateRejectsUnsupportedDimension(t *testing.T) {
	raw := mustJSON(t, map[string]any{
		"journal_id":           uuid.NewString(),
		"debit_account_id":     uuid.NewString(),
		"credit_account_id":    uuid.NewString(),
		"dimension_crosswalks": map[string]any{"invented_dimension": map[string]any{"EXT": map[string]any{"cost_center_id": uuid.NewString()}}},
	})
	if err := ValidateJournalTemplate(raw); !errors.Is(err, ErrDimensionUnmapped) {
		t.Fatalf("error = %v, want ErrDimensionUnmapped", err)
	}
}
