CREATE DATABASE IF NOT EXISTS modelgate;

CREATE TABLE IF NOT EXISTS modelgate.llm_requests (
    request_id        String,
    ts                DateTime64(3, 'UTC'),
    project_id        String,
    api_key_id        String,
    provider          LowCardinality(String),
    model             LowCardinality(String),
    status_code       UInt16,
    error_type        LowCardinality(String),
    latency_ms        UInt32,
    ttfb_ms           UInt32,
    prompt_tokens     UInt32,
    completion_tokens UInt32,
    cost_usd          Float64,
    cache_status      LowCardinality(String),
    streamed          UInt8,
    fallback_used     UInt8,
    prompt            String,
    response          String
) ENGINE = MergeTree
PARTITION BY toYYYYMM(ts)
ORDER BY (project_id, ts);

-- Per-minute rollup for fast dashboard time-series queries
CREATE MATERIALIZED VIEW IF NOT EXISTS modelgate.llm_requests_1m_mv
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(bucket)
ORDER BY (project_id, provider, model, bucket)
AS SELECT
    project_id,
    provider,
    model,
    toStartOfMinute(ts) AS bucket,
    count() AS request_count,
    countIf(status_code >= 400) AS error_count,
    countIf(cache_status != 'miss') AS cache_hit_count,
    sum(prompt_tokens) AS total_prompt_tokens,
    sum(completion_tokens) AS total_completion_tokens,
    sum(cost_usd) AS total_cost_usd,
    sum(latency_ms) AS total_latency_ms
FROM modelgate.llm_requests
GROUP BY project_id, provider, model, bucket;
