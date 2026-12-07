ALTER TABLE outbox_messages
    DROP COLUMN IF EXISTS fencing_token;
