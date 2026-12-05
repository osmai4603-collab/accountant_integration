ALTER TABLE connector_checkpoints
    ADD COLUMN IF NOT EXISTS pull_lease_owner TEXT,
    ADD COLUMN IF NOT EXISTS pull_lease_until TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_connector_checkpoints_pull_lease
    ON connector_checkpoints (pull_lease_until)
    WHERE pull_lease_owner IS NOT NULL;
