ALTER TABLE connected_systems
    ADD COLUMN previous_secret_ref TEXT,
    ADD COLUMN secret_grace_until TIMESTAMPTZ;

CREATE TABLE connector_checkpoints (
    connected_system_id UUID PRIMARY KEY REFERENCES connected_systems(id) ON DELETE CASCADE,
    state JSONB NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(state) = 'object'),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE connector_file_imports (
    connected_system_id UUID NOT NULL REFERENCES connected_systems(id) ON DELETE CASCADE,
    checksum_sha256 TEXT NOT NULL CHECK (checksum_sha256 ~ '^[0-9a-f]{64}$'),
    status TEXT NOT NULL CHECK (status IN ('PROCESSING', 'IMPORTED')),
    import_token UUID NOT NULL,
    lease_until TIMESTAMPTZ NOT NULL,
    imported_at TIMESTAMPTZ,
    PRIMARY KEY (connected_system_id, checksum_sha256)
);

CREATE TABLE connector_oauth_tokens (
    connected_system_id UUID PRIMARY KEY REFERENCES connected_systems(id) ON DELETE CASCADE,
    access_token_ciphertext BYTEA NOT NULL,
    refresh_token_ciphertext BYTEA,
    token_type TEXT NOT NULL DEFAULT 'Bearer',
    expires_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
