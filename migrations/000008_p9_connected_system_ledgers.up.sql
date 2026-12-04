-- P9-01: an empty allowlist intentionally authorizes no ledgers.
ALTER TABLE connected_systems
    ADD COLUMN allowed_ledger_ids TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[];

ALTER TABLE connected_systems
    ADD CONSTRAINT connected_systems_allowed_ledger_ids_no_empty_values
    CHECK (array_position(allowed_ledger_ids, '') IS NULL);
