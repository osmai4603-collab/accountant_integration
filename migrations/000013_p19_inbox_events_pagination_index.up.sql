CREATE INDEX IF NOT EXISTS idx_inbox_events_tenant_company_received_event
    ON inbox_events (tenant_id, company_id, received_at DESC, event_id DESC);
