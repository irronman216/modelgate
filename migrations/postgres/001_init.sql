CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL DEFAULT 'admin',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS projects (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS api_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    key_hash TEXT NOT NULL UNIQUE,
    key_prefix TEXT NOT NULL,
    rate_limit_rpm INTEGER NOT NULL DEFAULT 60,
    daily_budget_usd DOUBLE PRECISION NOT NULL DEFAULT 5.0,
    monthly_budget_usd DOUBLE PRECISION NOT NULL DEFAULT 50.0,
    allowed_models TEXT[] NOT NULL DEFAULT '{}',
    expires_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_used_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_api_keys_key_hash ON api_keys (key_hash);

CREATE TABLE IF NOT EXISTS models (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider TEXT NOT NULL,
    model_name TEXT NOT NULL UNIQUE,
    alias TEXT,
    input_price_per_1k DOUBLE PRECISION NOT NULL DEFAULT 0,
    output_price_per_1k DOUBLE PRECISION NOT NULL DEFAULT 0,
    active BOOLEAN NOT NULL DEFAULT TRUE
);

-- Seed default admin user and default project for Mode 1 key management
INSERT INTO users (id, email, password_hash, role)
VALUES (
    '00000000-0000-0000-0000-000000000001',
    'admin@modelgate.local',
    'not-used-yet',
    'admin'
)
ON CONFLICT (email) DO NOTHING;

INSERT INTO projects (id, name, owner_id)
VALUES (
    '00000000-0000-0000-0000-000000000001',
    'default',
    '00000000-0000-0000-0000-000000000001'
)
ON CONFLICT (id) DO NOTHING;

-- Seed initial model catalog and pricing
INSERT INTO models (provider, model_name, alias, input_price_per_1k, output_price_per_1k, active)
VALUES
    ('openai', 'gpt-4o', 'smart', 0.0025, 0.0100, TRUE),
    ('openai', 'gpt-4o-mini', 'fast', 0.00015, 0.0006, TRUE),
    ('gemini', 'gemini-3.5-flash-lite', 'fast', 0.00010, 0.0004, TRUE),
    ('gemini', 'gemini-2.5-pro', 'smart', 0.00125, 0.0100, TRUE),
    ('ollama', 'llama3.2', 'cheap', 0.0, 0.0, TRUE)
ON CONFLICT (model_name) DO NOTHING;
