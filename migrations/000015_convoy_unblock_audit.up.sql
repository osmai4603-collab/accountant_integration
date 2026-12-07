-- ARCH-005: controlled convoy unblock. Adds an explicit bypass marker so a
-- TERMINAL_FAILED/ENGINE_REJECTED head can be skipped by the sequential convoy
-- only after an audited operator action. Default blocking behavior is unchanged
-- while convoy_bypassed_at remains NULL.

ALTER TABLE inbox_events
    ADD COLUMN IF NOT EXISTS convoy_bypassed_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS convoy_bypass_reason TEXT;

COMMENT ON COLUMN inbox_events.convoy_bypassed_at IS
    'Set only by an audited operator bypass (ARCH-005). A non-NULL value allows later convoy items to proceed past a TERMINAL_FAILED/ENGINE_REJECTED head without deleting history.';
COMMENT ON COLUMN inbox_events.convoy_bypass_reason IS
    'Operator-supplied reason recorded at convoy bypass time; full audit trail lives in audit_records.';

CREATE INDEX IF NOT EXISTS idx_inbox_events_convoy_bypassed
    ON inbox_events (ordering_key, received_at ASC)
    WHERE convoy_bypassed_at IS NOT NULL;
