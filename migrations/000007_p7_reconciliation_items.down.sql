ALTER TABLE reconciliation_items
    DROP CONSTRAINT IF EXISTS reconciliation_items_child_counts_nonnegative;

ALTER TABLE reconciliation_items
    DROP CONSTRAINT IF EXISTS reconciliation_items_discrepancy_type_check;

ALTER TABLE reconciliation_items
    ADD CONSTRAINT reconciliation_items_discrepancy_type_check CHECK (
        discrepancy_type IN ('MISSING','DUPLICATE','DELAYED','REJECTED','VALUE_MISMATCH')
    );

ALTER TABLE reconciliation_items
    DROP COLUMN IF EXISTS posting_disposition,
    DROP COLUMN IF EXISTS posting_set_status,
    DROP COLUMN IF EXISTS posting_policy,
    DROP COLUMN IF EXISTS posted_child_count,
    DROP COLUMN IF EXISTS expected_child_count,
    DROP COLUMN IF EXISTS mapping_version,
    DROP COLUMN IF EXISTS rule_version,
    DROP COLUMN IF EXISTS knowledge_release_id;
