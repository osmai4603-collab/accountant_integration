package reliability

import (
	"context"
	testutil "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/testutil"
	"testing"
)

func TestP13OperationalMetricsSnapshot(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	store, err := NewOperationalMetricsStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := store.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.InboxDepth["QUEUED"] != 0 || snapshot.OutboxDepth["PENDING"] != 0 ||
		snapshot.DeadLetterDepth != 0 || snapshot.EventsReceivedPerSecond != 0 ||
		snapshot.ProcessingDurationSecond != 0 || snapshot.ReconciliationItems["OPEN"] != 0 {
		t.Fatalf("empty database metrics = %#v", snapshot)
	}
}
