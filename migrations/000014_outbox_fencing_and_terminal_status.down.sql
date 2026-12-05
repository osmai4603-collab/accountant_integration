UPDATE outbox_messages
SET status = 'RETRY_WAIT',
    next_retry_at = COALESCE(next_retry_at, NOW()),
    lease_owner = NULL,
    lease_until = NULL
WHERE status = 'DEAD_LETTER';

ALTER TABLE outbox_messages DROP CONSTRAINT IF EXISTS outbox_messages_status_check;
ALTER TABLE outbox_messages
    ADD CONSTRAINT outbox_messages_status_check
    CHECK (status IN ('PENDING','PROCESSING','RETRY_WAIT','DELIVERED'));
