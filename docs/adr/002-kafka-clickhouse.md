# ADR 002: Async Kafka (Redpanda) + ClickHouse Analytics Pipeline

## Context
Writing prompt/response logs synchronously to PostgreSQL on every LLM request would add latency to the hot path and bloat the transactional database.

## Decision
Publish `RequestEvent` messages asynchronously from the gateway to Redpanda (`llm.requests`) using a non-blocking buffered channel, and batch-insert them via `cmd/ingestor` into ClickHouse (`MergeTree` + `SummingMergeTree` 1-minute rollup) with a dead-letter topic (`llm.requests.dlq`).

## Consequences
- Gateway hot-path latency stays independent of analytics DB writes.
- ClickHouse handles high-volume percentile (`quantile(0.95)`) and time-series queries in milliseconds.
