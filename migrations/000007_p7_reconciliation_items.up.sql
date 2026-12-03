-- P7-02 reconciliation evidence for UFIS 1-to-0 and 1-to-N outcomes.

ALTER TABLE reconciliation_items
    ADD COLUMN IF NOT EXISTS knowledge_release_id UUID REFERENCES ufis_knowledge_releases(id) ON DELETE RESTRICT,
    ADD COLUMN IF NOT EXISTS rule_version TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS mapping_version TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS expected_child_count INT,
    ADD COLUMN IF NOT EXISTS posted_child_count INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS posting_policy TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS posting_set_status TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS posting_disposition TEXT NOT NULL DEFAULT '';

ALTER TABLE reconciliation_items
    DROP CONSTRAINT IF EXISTS reconciliation_items_discrepancy_type_check;

ALTER TABLE reconciliation_items
    ADD CONSTRAINT reconciliation_items_discrepancy_type_check CHECK (
        discrepancy_type IN (
            'MISSING',
            'DUPLICATE',
            'DELAYED',
            'REJECTED',
            'VALUE_MISMATCH',
            'DEFERRED',
            'PENDING',
            'UNSUBSTANTIATED_NO_IMPACT',
            'PARTIAL_N_EVENT_MISMATCH'
        )
    );

ALTER TABLE reconciliation_items
    ADD CONSTRAINT reconciliation_items_child_counts_nonnegative CHECK (
        (expected_child_count IS NULL OR expected_child_count >= 0)
        AND posted_child_count >= 0
    );

COMMENT ON COLUMN reconciliation_items.knowledge_release_id IS
    'UFIS release evidence for the derived event or no-impact decision.';
COMMENT ON COLUMN reconciliation_items.posting_disposition IS
    'Policy-aware classification of an incomplete ADQ-07 posting set.';
