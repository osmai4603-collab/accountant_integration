DROP TABLE IF EXISTS connector_oauth_tokens;
DROP TABLE IF EXISTS connector_file_imports;
DROP TABLE IF EXISTS connector_checkpoints;

ALTER TABLE connected_systems
    DROP COLUMN IF EXISTS secret_grace_until,
    DROP COLUMN IF EXISTS previous_secret_ref;
