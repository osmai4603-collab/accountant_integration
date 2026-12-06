package ingestion

import (
	"errors"
	"testing"

	"github.com/osmai4603-collab/accountant_integration/internal/ingestion"
)

func TestClassifyDuplicateReturnsOriginalIdentityOnlyForMatchingDigest(t *testing.T) {
	duplicate, err := classifyDuplicate([]existingInboxEvent{{id: "original", correlation: "correlation", digest: "sha256"}}, "sha256")
	if err != nil || !duplicate.Duplicate || duplicate.EventID != "original" || duplicate.CorrelationID != "correlation" {
		t.Fatalf("duplicate = %#v, err = %v", duplicate, err)
	}
	if _, err := classifyDuplicate([]existingInboxEvent{{id: "original", digest: "old"}}, "new"); !errors.Is(err, ingestion.ErrIdempotencyConflict) {
		t.Fatalf("mismatched digest error = %v", err)
	}
	if _, err := classifyDuplicate([]existingInboxEvent{{id: "one"}, {id: "two"}}, ""); !errors.Is(err, ingestion.ErrIdempotencyConflict) {
		t.Fatalf("ambiguous unique collision error = %v", err)
	}
}
