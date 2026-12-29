# ModelGate: LLM Gateway & Observability Platform

> One OpenAI-compatible API in front of every AI model. Route, cache, rate-limit, fail over, and watch every token and dollar in real time.

## Architecture

```text
Client App (OpenAI SDK / curl)
       │
       ▼  POST /v1/chat/completions (Authorization: Bearer mg_live_...)
┌────────────────────────────────────────────────────────────────────┐
│                        ModelGate Gateway (Go)                      │
│  Auth (SHA-256) ─► Rate Limit (Redis Lua) ─► Budget ─► Exact/Sem   │
│  Cache ─► Router & Circuit Breaker ─► OpenAI / Gemini / Ollama     │
└──────┬───────────────────────┬──────────────────────────┬──────────┘
       │                       │                          │
       ▼                       ▼                          ▼
  PostgreSQL (+pgvector)     Redis 7              Redpanda (Kafka)
  keys, models, vectors   limits, budgets, cache          │
                                                          ▼
                                                  Ingestor (Go)
                                                          │
                                                          ▼
  Next.js 15 Web (:3000) ◄── Admin API (:8081) ◄── ClickHouse (MergeTree)
```

## Features
- **OpenAI-Compatible Gateway (`:8080`):** `POST /v1/chat/completions` (JSON + SSE streaming), `GET /v1/models`, `GET /v1/usage`, `GET /healthz`, `GET /metrics`.
- **Multi-Provider Adapters:** OpenAI, Google Gemini (native REST translation), and Ollama (local).
- **Mode 1 Managed Keys (`keyctl` & Admin API):** Issue `mg_live_...` keys stored as SHA-256 hashes with per-key RPM limits, daily/monthly USD budgets, and model allowlists.
- **Exact & Semantic Caching:** Redis exact-match cache + `pgvector` HNSW cosine-similarity cache (`0.95` threshold, project-isolated).
- **Resilience:** Model aliases (`smart`, `fast`, `cheap`) with fallback chains, exponential backoff retries, and per-provider circuit breakers.
- **Real-Time Analytics:** Non-blocking Kafka producer → ClickHouse batch ingestor (`llm.requests` + `llm.requests.dlq`) + 1-minute materialized rollups.
- **Next.js 15 Dashboard (`web/`):** Full-width animated landing page (`/`), JWT admin login (`/login`), Control Plane dashboard (`/dashboard` with live SSE, KPIs, keys, logs inspector), and public key quota portal (`/usage`).

## Quick Start

### 1. Local Development
```bash
cp .env.example .env
docker-compose up -d            # Postgres (+pgvector), Redis, Redpanda, ClickHouse, Prometheus, Grafana

# Terminal 1-3: Go services
make run                        # Gateway on :8080
make run-admin                  # Admin API on :8081
make run-ingestor               # Kafka -> ClickHouse ingestor

# Terminal 4: Web UI
cd web && npm install && npm run dev
```

### 2. Full Containerized Stack
```bash
docker-compose --profile full up -d --build
```

### 3. Issue a Key & Send a Request
```bash
go run ./cmd/keyctl create -name "demo" -rpm 60 -daily 5.00

curl http://localhost:8080/v1/chat/completions \
  -H "Authorization: Bearer mg_live_YOUR_KEY" \
  -H "Content-Type: application/json" \
  -d '{"model":"fast","messages":[{"role":"user","content":"Explain Kafka simply"}],"stream":true}'
```

## Testing & Load Testing
```bash
make test                       # Go unit & handler tests
cd web && npx tsc --noEmit      # Next.js TypeScript check
k6 run loadtest/smoke.js        # k6 load test
```

## Kubernetes (Helm)
```bash
helm install modelgate ./deploy/helm/modelgate
```

## Architecture Decision Records
- [ADR 001: Modular Monolith First](docs/adr/001-modular-monolith.md)
- [ADR 002: Async Kafka + ClickHouse Pipeline](docs/adr/002-kafka-clickhouse.md)
- [ADR 003: Semantic Caching with pgvector](docs/adr/003-pgvector-semantic-cache.md)
