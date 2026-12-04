CREATE TABLE IF NOT EXISTS fx_rates (
    id UUID PRIMARY KEY,
    from_currency TEXT NOT NULL CHECK (from_currency ~ '^[A-Z]{3}$'),
    to_currency TEXT NOT NULL CHECK (to_currency ~ '^[A-Z]{3}$'),
    rate NUMERIC(38,18) NOT NULL CHECK (rate > 0),
    source TEXT NOT NULL,
    effective_at TIMESTAMPTZ NOT NULL,
    quoted_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_fx_rates_lookup
    ON fx_rates(from_currency, to_currency, effective_at DESC);
