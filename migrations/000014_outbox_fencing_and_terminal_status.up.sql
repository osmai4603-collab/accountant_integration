DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conrelid = 'outbox_messages'::regclass
          AND conname = 'outbox_messages_status_check'
    ) THEN
        ALTER TABLE outbox_messages DROP CONSTRAINT outbox_messages_status_check;
    END IF;

    ALTER TABLE outbox_messages
        ADD CONSTRAINT outbox_messages_status_check
        CHECK (status IN ('PENDING','PROCESSING','RETRY_WAIT','DELIVERED','DEAD_LETTER'));
END $$;
