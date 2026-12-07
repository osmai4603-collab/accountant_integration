package mapping

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// ValidateJournalTemplate validates a UFIS accounting journal template with the
// same structural rules enforced by MapDerivedMany. It rejects unknown fields
// and rule-owned fields so the administrative gateway cannot publish a mapping
// that the worker would later fail to execute.
func ValidateJournalTemplate(raw json.RawMessage) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' || !json.Valid(trimmed) {
		return fmt.Errorf("%w: journal template must be a JSON object", ErrInvalidMapping)
	}
	lower := strings.ToLower(string(trimmed))
	if strings.Contains(lower, "eligibility_predicate") || strings.Contains(lower, "recognition_basis") {
		return fmt.Errorf("%w: journal template must not contain rule fields", ErrInvalidMapping)
	}

	var template derivedJournalTemplate
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&template); err != nil {
		return fmt.Errorf("%w: decode journal template: %v", ErrInvalidMapping, err)
	}
	parts, err := normalizeJournalParts(template)
	if err != nil {
		return err
	}
	for _, part := range parts {
		if _, _, err := resolveDerivedPartAccounts(template, part); err != nil {
			return err
		}
	}
	for key := range template.DimensionCrosswalks {
		switch key {
		case "financial_event_code", "source_line_key", "semantic_target_key", "business_discriminator":
		default:
			return fmt.Errorf("%w: derived event does not carry source dimension %q", ErrDimensionUnmapped, key)
		}
	}
	return nil
}
