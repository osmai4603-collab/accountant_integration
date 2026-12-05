DROP INDEX IF EXISTS idx_connector_checkpoints_pull_lease;

ALTER TABLE connector_checkpoints
    DROP COLUMN IF EXISTS pull_lease_until,
    DROP COLUMN IF EXISTS pull_lease_owner;
