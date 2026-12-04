ALTER TABLE connected_systems
    DROP CONSTRAINT IF EXISTS connected_systems_allowed_ledger_ids_no_empty_values;

ALTER TABLE connected_systems
    DROP COLUMN IF EXISTS allowed_ledger_ids;
