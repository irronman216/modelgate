# ADR 003: Semantic Caching with pgvector HNSW

## Context
Exact-match Redis caching misses paraphrases of the same question. Introducing a separate vector database would add another stateful service to operate.

## Decision
Enable `pgvector` inside the existing PostgreSQL 16 instance (`migrations/postgres/002_semantic_cache.sql`) with an HNSW cosine index (`vector_cosine_ops`), scoped strictly by `project_id` and `model` with a `0.95` default similarity threshold and temperature guard (`<= 0.2`).

## Consequences
- Zero extra vector database to deploy or back up.
- Cross-tenant data leaks are prevented via `project_id` filtering.
