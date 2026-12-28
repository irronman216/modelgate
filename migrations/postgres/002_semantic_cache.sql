CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE IF NOT EXISTS cache_entries (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id   UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    model        TEXT NOT NULL,
    prompt_hash  TEXT NOT NULL,
    embedding    vector(768) NOT NULL,
    response     JSONB NOT NULL,
    tokens_saved INTEGER NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at   TIMESTAMPTZ NOT NULL,
    hits         INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_cache_entries_project_model
    ON cache_entries (project_id, model);

CREATE INDEX IF NOT EXISTS idx_cache_entries_hnsw
    ON cache_entries USING hnsw (embedding vector_cosine_ops);
