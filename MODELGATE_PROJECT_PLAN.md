# ModelGate: LLM Gateway & Observability Platform

> One API in front of every AI model. Route, cache, rate-limit, fail over, and watch every token and rupee in real time.

---

## 1. What We Are Building (Simple Words)

Apps that use AI (ChatGPT, Gemini, Claude, local models) usually talk to each provider directly. That creates problems:

| Problem | What it causes |
|---|---|
| No visibility | Nobody knows who is spending how much, on which model |
| Provider outage | If one provider goes down, the app breaks |
| Abuse / spam | One user or key can burn the whole budget |
| Repeated questions | The same (or very similar) prompt is paid for again and again |
| Vendor lock-in | Switching provider means rewriting code |

**ModelGate** is a middle layer (a "reception desk for AI models"). Apps send requests to ModelGate using the standard OpenAI-style API. ModelGate then:

1. Checks the API key and its budget
2. Applies rate limits
3. Looks for a cached answer (exact or semantically similar)
4. Picks the best provider and fails over if one is down
5. Streams the answer back
6. Logs every request (latency, tokens, cost, status) to a pipeline
7. Shows everything on a live dashboard

```
Your App  ──►  [ ModelGate ]  ──►  OpenAI / Gemini / Anthropic / Ollama (local)
                    │
                    └──► Kafka ──► ClickHouse ──► Dashboard (Next.js)
```

---

## 2. Goals and Non-Goals

### Goals
- OpenAI-compatible endpoint, so any existing SDK works by changing only `base_url`
- Streaming (SSE) support, as that is how chat UIs work
- Low overhead: gateway adds only a few ms on top of the provider
- Real-time analytics with a clean dashboard
- Runs fully with `docker compose up`, and also on Kubernetes
- Strong documentation, architecture diagram and benchmark numbers (portfolio value)

### Non-Goals (for v1)
- Training or hosting our own models
- Billing/payments for end users
- Multi-region deployment
- Being a full replacement for production gateways such as LiteLLM or Portkey (this is a learning + portfolio project)

---

## 3. Features

### 3.1 MVP (must have)
- [ ] `POST /v1/chat/completions` (OpenAI-compatible, streaming and non-streaming)
- [ ] Provider adapters: OpenAI, Google Gemini, and Ollama (local, free for testing)
- [ ] ModelGate key management (create, revoke, list) with hashed storage, issued from your main provider key (Mode 1)
- [ ] Per-key limits: rate limit, daily/monthly budget, allowed models
- [ ] `GET /v1/usage` endpoint and a "Check My Usage" page so a user can see their own remaining limit
- [ ] Per-key rate limiting (token bucket in Redis)
- [ ] Per-key budget limits (daily/monthly cost cap)
- [ ] Exact-match response cache (Redis)
- [ ] Automatic fallback chain (e.g. OpenAI → Gemini → Ollama)
- [ ] Request logging to Kafka, then ClickHouse
- [ ] Dashboard: requests/min, latency percentiles, cost per model, error rate, cache hit rate
- [ ] Docker Compose setup

### 3.2 Core v1 (should have)
- [ ] Semantic cache using embeddings + pgvector (similar prompts reuse answers)
- [ ] Model routing rules (e.g. "short prompts go to the cheap model")
- [ ] Retry with exponential backoff + circuit breaker per provider
- [ ] Provider health checks
- [ ] Prompt/response log explorer with search and filters
- [ ] Model price table and automatic cost calculation
- [ ] Prometheus metrics + Grafana dashboards for system health
- [ ] Kubernetes manifests (kind/minikube) with Helm chart
- [ ] GitHub Actions CI (lint, test, build, push images)
- [ ] Load-test report with k6

### 3.3 Nice to have (v1.5)
- [ ] Multi-user dashboard login with teams/projects
- [ ] Alerts (Slack/Discord/email webhook) on budget or error spikes
- [ ] PII redaction (mask emails/phones before logging)
- [ ] Request/response replay for debugging
- [ ] A/B testing between two models

---

## 4. Key Model: Provider Keys, ModelGate Keys and Usage Tracking

This section explains who owns which key, how users get their own limited keys, how they check their insights, and how every number (cost, limits, budgets) is calculated.

### 4.1 Two Different Kinds of Keys

| | **Provider key** | **ModelGate key** |
|---|---|---|
| Example | `sk-...` (OpenAI), Gemini key | `mg_live_a8f3...` |
| Who owns it | **You** (the admin) | Issued by the gateway |
| Where it lives | `.env` locally, secrets in production | PostgreSQL (stored as a SHA-256 hash) |
| Who sees it | Nobody except the server | The user or app it was issued to |
| Who sets its limits | The provider (OpenAI, Google) | **You**, per key |
| Used for | Gateway to provider calls | App to gateway calls |

> OpenAI does not know ModelGate keys exist. Only the gateway does. That is why the gateway can enforce limits (per-key budget, rate limit, allowed models) that the provider itself does not offer.

### 4.2 Mode 1: Managed Keys (Build This First, MVP)

The user has **no** provider key. You give them a ModelGate sub-key, and the gateway uses **your** provider key behind the scenes.

```
Your main OpenAI key (in .env, hidden from everyone)
        │
        ├── mg_live_aaa  →  Friend 1's project   (limit $2/day, 60 req/min)
        ├── mg_live_bbb  →  Friend 2's project   (limit $5/day, 30 req/min)
        └── mg_live_ccc  →  Your own project     (no limit)

User's app ──(mg_live_aaa)──► ModelGate ──(your key from .env)──► OpenAI
                                  │
                                  └─► logs usage under mg_live_aaa
```

Flow:
1. Admin creates a ModelGate key in the dashboard and sets its limits: rate limit, daily/monthly budget, allowed models.
2. The key is shown **once**. Only its hash is saved.
3. The user puts that key in their project instead of a real provider key.
4. Every request is checked against that key's limits, then forwarded using the admin's provider key.
5. Every request is logged under that ModelGate key.
6. The user sees **only their own** insights. The admin sees everything, including the total provider bill.
7. If someone misuses a key, the admin revokes **only that key**. The main provider key and all other keys keep working.

Rules:
- A random or fake key returns `401 Unauthorized`.
- A user who pastes their own `sk-...` key into Mode 1 gets `401`, because only gateway-issued keys are valid here. This is intended.
- The user never sees your main provider key.

### 4.3 Mode 2: Bring Your Own Key, BYOK (Later Extension)

The user **already has** their own provider key and wants limits and insights on top of it.

```
User's app ──(mg_live_xyz)──► ModelGate ──(user's own sk-... from encrypted DB)──► OpenAI
```

Flow:
1. The user signs up on the web app and pastes their `sk-...` key once.
2. The gateway **encrypts** it (AES-256-GCM, master key from env or KMS) and stores it. It is never saved in plain text and never logged.
3. The dashboard gives them a ModelGate key and a base URL.
4. In their app they change two lines:
   ```python
   client = OpenAI(
       base_url="https://your-modelgate.com/v1",   # was https://api.openai.com/v1
       api_key="mg_live_xyz"                        # their ModelGate key
   )
   ```
5. Their requests now use their own provider key, so **they pay the provider**. ModelGate still tracks usage and enforces limits.

Important truths about BYOK:
- **Insights only exist for traffic that passes through ModelGate.** Entering a key alone shows nothing, because the provider does not report what the user did elsewhere.
- A browser extension does **not** help, because most AI apps call the provider from a server, not the browser. Use a web dashboard plus a changed `base_url`.
- Storing other people's secrets is a big responsibility (encryption, key rotation, breach planning). That is why it comes after the MVP.

| | Mode 1 (your key) | Mode 2 (their key) |
|---|---|---|
| User needs a provider account | No | Yes |
| Who pays the provider | You | They do |
| Extra work for you | Low | Encrypted secret storage |
| Best for | MVP, demos, friends, classmates | Later version |

### 4.4 How a User Checks Their Insights and Remaining Limit

Two ways, both read-only and scoped to **that key only**:

**A) API:** `GET /v1/usage` with `Authorization: Bearer mg_live_xxx`

```json
{
  "key_name": "Friend 1 - Notes App",
  "requests_this_minute": 12,
  "rate_limit_per_minute": 60,
  "spent_today_usd": 0.43,
  "daily_budget_usd": 2.00,
  "remaining_today_usd": 1.57,
  "spent_this_month_usd": 6.10,
  "monthly_budget_usd": 20.00,
  "cache_hit_rate": 0.31,
  "avg_latency_ms": 820,
  "resets_at": "2026-12-12T00:00:00Z"
}
```

**B) "Check My Usage" page** on the web app: the user pastes their `mg_` key and sees progress bars (budget used, rate limit), charts (requests, cost, latency over 7 or 30 days) and their recent requests. No full account login is needed for this page.

Safety for the usage page:
- Send the key only over HTTPS and never log it.
- Rate-limit the usage endpoint itself to prevent key guessing.
- Show only data that belongs to that key.
- Consider optional email/password accounts later so users do not keep pasting keys.

### 4.5 How Every Number Is Calculated

**Cost of one request**
```
cost_usd = (prompt_tokens / 1,000,000 x input_price_per_1M)
         + (completion_tokens / 1,000,000 x output_price_per_1M)
```
- Token counts come from the provider's `usage` field in the response. Do not guess.
- Prices come from the `models` table, which you update when providers change prices.
- Example: 1,000 input and 500 output tokens on a model priced $0.15 and $0.60 per 1M gives
  `1000 x 0.15 / 1M = 0.00015` plus `500 x 0.60 / 1M = 0.0003`, total **$0.00045**.
- Cache hit costs **$0** and the saved amount is recorded as "money saved".

**Budget tracking**
- Redis counter per key per day: `budget:{key_id}:{YYYYMMDD}`, expiring at midnight. A monthly counter works the same way.
- **Before** a request: if `spent_today >= daily_budget`, reject.
- **After** a response: add the real cost with an atomic `INCRBYFLOAT`.
- Postgres keeps the permanent totals. ClickHouse keeps per-request detail for charts.

**Rate limiting (token bucket, Redis + Lua)**
- Each key has a bucket with capacity = `rate_limit_per_minute`.
- Each request consumes 1 token. Tokens refill over time (for example 1 per second for 60/min).
- Empty bucket returns `429 Too Many Requests` with a `Retry-After` header.
- The check and decrement happen inside one Lua script so concurrent requests cannot cheat.

**Streaming caveat**
- With streaming, the final token count arrives at the **end** of the stream (use `stream_options: {"include_usage": true}` for OpenAI-style providers, or estimate with a tokenizer as fallback).
- So: check the budget **before** the call, record actual cost **after** the stream finishes.
- Optional: reserve an estimated worst-case cost up front and adjust afterward, so many parallel requests cannot all slip past the budget.

**Error codes**
| Situation | Status |
|---|---|
| Missing or invalid ModelGate key | `401` |
| Key revoked | `401` |
| Rate limit exceeded | `429` + `Retry-After` |
| Budget exceeded | `402` (or `429` with a clear message) |
| Model not allowed for this key | `403` |
| Provider failed after all fallbacks | `502` / `503` |

### 4.6 Key Lifecycle
- **Create:** generate 32+ random bytes, format as `mg_live_<random>`, show once, store `SHA-256(key)` and a short `key_prefix` (for display like `mg_live_a8f3...`).
- **Scope per key:** name, project, rate limit, daily/monthly budget, allowed models or aliases, optional expiry.
- **Validate:** hash the incoming key, look up by hash (cache the result in memory for a few seconds).
- **Rotate:** create a new key, keep the old one valid for a grace period, then revoke it.
- **Revoke:** set `revoked_at`. Takes effect immediately after the in-memory cache expires.
- **Audit:** record `last_used_at` and who created or revoked a key.

### 4.7 Safety Rules for the Main Provider Key
- `.env` is listed in `.gitignore` and **never committed**. Commit only `.env.example` with fake values.
- In production, use real secrets (Docker/K8s secrets, cloud secret manager), not a file on disk.
- Set a **hard monthly spending cap** on your OpenAI/Gemini account as a backup, in case a bug in your limits lets spend run away.
- Never print provider keys in logs, error messages or the dashboard.
- If the main key leaks, rotate it at the provider. ModelGate keys keep working because users never held the main key.

---

## 5. Architecture

### 5.1 High-Level Diagram

```
                    ┌──────────────────────────────┐
                    │        Client Apps           │
                    │ (OpenAI SDK, curl, your apps)│
                    └──────────────┬───────────────┘
                                   │ HTTPS (OpenAI-compatible)
                                   ▼
┌──────────────────────────────────────────────────────────────┐
│                      GATEWAY  (Go)                           │
│  Auth → RateLimit → Budget → Cache → Router → Provider call  │
│                                         │                    │
│                              Streaming response (SSE)        │
└───────┬──────────────┬─────────────────┬──────────────┬──────┘
        │ gRPC         │ gRPC            │ Redis        │ Kafka
        ▼              ▼                 ▼              ▼
┌──────────────┐ ┌─────────────┐  ┌───────────┐  ┌──────────────┐
│  KEY SERVICE │ │CACHE SERVICE│  │   Redis   │  │ Topic:       │
│  (Go, gRPC)  │ │ (Go, gRPC)  │  │ limits +  │  │ llm.requests │
│ keys,budgets │ │ embeddings +│  │ exact     │  └──────┬───────┘
└──────┬───────┘ │  pgvector   │  │ cache     │         │
       │         └──────┬──────┘  └───────────┘         ▼
       ▼                ▼                        ┌──────────────┐
  ┌─────────────────────────┐                    │  INGESTOR    │
  │ PostgreSQL (+ pgvector) │                    │ (Go consumer)│
  └─────────────────────────┘                    └──────┬───────┘
                                                        ▼
                                                 ┌─────────────┐
 ┌────────────────┐   REST/SSE   ┌────────────┐  │ ClickHouse  │
 │ Next.js        │◄────────────►│ ADMIN API  │◄─┤ (analytics) │
 │ Dashboard      │              │ (Go, REST) │  └─────────────┘
 └────────────────┘              └────────────┘

 Prometheus ◄── metrics from all services ──► Grafana
```

### 5.2 Request Lifecycle (step by step)

1. Client sends `POST /v1/chat/completions` with `Authorization: Bearer mg_xxx`.
2. **Auth**: gateway asks Key Service (gRPC) to validate the key (result cached briefly in memory).
3. **Rate limit**: Redis token bucket (Lua script, so it is atomic). Over limit gives `429`.
4. **Budget check**: spend so far vs. limit. Over budget gives `402/429`.
5. **Exact cache**: hash of (model + messages + params). Hit returns instantly.
6. **Semantic cache**: embed the prompt, search pgvector for similarity above threshold (e.g. 0.95). Hit returns the stored answer.
7. **Router**: choose provider/model using rules and health. Build the fallback chain.
8. **Provider call**: forward the request. Stream chunks back to the client as they arrive.
9. **On failure/timeout**: retry or move to the next provider in the chain.
10. **After response**: store in cache, then publish an event to Kafka (async, never blocks the response).
11. **Ingestor** consumes events and batch-inserts into ClickHouse.
12. **Dashboard** queries the Admin API, which queries ClickHouse (and Postgres for key data).

### 5.3 Build Strategy: Modular Monolith First, Split Later
Do **not** start with 6 microservices. Start with one Go binary with clean internal packages (`auth`, `ratelimit`, `cache`, `router`, `providers`). Once it works, extract Key Service and Cache Service behind gRPC. That way you learn microservices without drowning in setup on day one.

---

## 6. Tech Stack

| Layer | Technology | Why it is here |
|---|---|---|
| Gateway language | **Go 1.22+** | Fast, great concurrency, tiny binaries, standard for infra tools |
| HTTP framework | **Gin** or **Fiber** (or plain `net/http` + chi) | Simple routing and middleware |
| Internal RPC | **gRPC + Protocol Buffers** | Typed, fast service-to-service calls |
| Event streaming | **Kafka** (or **Redpanda**, lighter for local dev) | Decouples logging from the request path |
| Kafka client (Go) | `franz-go` or `segmentio/kafka-go` | Mature Go clients |
| Cache / rate limit | **Redis 7** | Atomic counters, TTL, Lua scripts |
| Relational DB | **PostgreSQL 16** | Keys, users, projects, prices, config |
| Vector search | **pgvector** | Semantic cache without a separate vector DB |
| Analytics DB | **ClickHouse** | Built for fast aggregations over millions of log rows |
| DB access (Go) | `sqlc` + `pgx`, `golang-migrate` | Type-safe SQL, versioned migrations |
| Embeddings | Provider embedding API, or **Ollama** (`nomic-embed-text`) locally | Needed for semantic cache |
| Frontend | **Next.js 15 (App Router) + TypeScript** | You already know it |
| UI | Tailwind CSS + shadcn/ui | Fast, clean UI |
| Charts | Recharts or Tremor | Live dashboards |
| Live updates | **SSE / WebSockets** | Real-time charts |
| Auth (dashboard) | JWT + refresh tokens (or Auth.js) | Admin login |
| Containers | **Docker + Docker Compose** | One-command local setup |
| Orchestration | **Kubernetes** (kind/minikube) + **Helm** | The "new big thing" to learn |
| Metrics | **Prometheus** + **Grafana** | Standard observability stack |
| Tracing | **OpenTelemetry** (+ Jaeger/Tempo) | Follow one request across services |
| Load testing | **k6** | Real performance numbers |
| CI/CD | **GitHub Actions** | Lint, test, build, push images to GHCR |
| Testing (Go) | `testing`, `testify`, `testcontainers-go` | Real DBs in integration tests |
| Testing (web) | Vitest + Playwright | Unit and E2E |

### New things you will learn
Go, gRPC/protobuf, Kafka, ClickHouse, pgvector, Redis Lua scripting, Kubernetes + Helm, Prometheus/Grafana, OpenTelemetry, k6 load testing, SSE streaming proxies, circuit breakers and resilience patterns.

---

## 7. Components in Detail

### 7.1 Gateway (`cmd/gateway`)
- Middleware chain: request ID → logging → auth → rate limit → budget → handler
- Handlers: `/v1/chat/completions`, `/v1/embeddings` (later), `/v1/models`, `/healthz`, `/metrics`
- Streaming: read provider's SSE stream and flush each chunk to the client immediately; accumulate the final text and usage in the background for cache and logging
- Timeouts everywhere (connect, first-byte, total)

### 7.2 Provider Adapters (`internal/providers`)
A common interface so adding a provider is easy:

```go
type Provider interface {
    Name() string
    Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error)
    ChatStream(ctx context.Context, req *ChatRequest) (<-chan StreamChunk, error)
    Health(ctx context.Context) error
}
```
Each adapter converts between the OpenAI format and the provider's own format.

### 7.3 Router (`internal/router`)
- Rules: model aliases (`fast`, `smart`, `cheap`) map to real models
- Fallback chain per alias, e.g. `smart → gpt-4o → gemini-pro → llama3 (local)`
- **Circuit breaker**: after N failures, skip a provider for a cool-down period
- Optional strategies: lowest cost, lowest latency, round robin, weighted

### 7.4 Key Service (gRPC)
- `ValidateKey`, `CreateKey`, `RevokeKey`, `GetBudgetStatus`, `RecordSpend`
- Keys are shown once, stored as SHA-256 hash, prefixed like `mg_live_xxxxx`
- Owns per-key limits (rate, budget, allowed models) and the usage summary used by `/v1/usage`
- Full key model, flow and calculations are in Section 4

### 7.5 Cache Service (gRPC)
- `Lookup(prompt, model, params)` returns a hit/miss with the stored answer
- `Store(prompt, answer, ...)`
- Embeds the prompt, queries pgvector with cosine similarity, and respects a per-key threshold and TTL
- **Safety**: never serve cache for requests with `temperature > 0.x` unless the user opted in; keep cache namespaced per API key/project so one customer's data never leaks to another

### 7.6 Ingestor (`cmd/ingestor`)
- Consumes `llm.requests` from Kafka
- Batches (e.g. every 1s or 1000 rows) into ClickHouse
- Handles retries and a dead-letter topic for bad messages

### 7.7 Admin API (`cmd/admin`)
- REST endpoints for the dashboard: stats, time series, logs, keys, providers, budgets
- SSE endpoint `/stream/metrics` for live updates

### 7.8 Dashboard (`web/`)
| Page | Shows |
|---|---|
| Overview | Requests/min, error rate, p50/p95/p99 latency, total cost today, cache hit rate |
| Models & Providers | Cost, latency and failure rate per model; provider health status |
| API Keys | Create/revoke ModelGate keys, set limits, usage per key, budget bars |
| Check My Usage (public) | User pastes their `mg_` key and sees their own remaining limit, cost and request charts |
| Logs Explorer | Searchable table of requests, with prompt/response drawer |
| Cache | Hit rate, money saved, top cached prompts |
| Settings | Routing rules, fallback chains, price table, rate limits |

---

## 8. Data Design

### 8.1 PostgreSQL

```sql
-- users / projects
users(id, email, password_hash, role, created_at)
projects(id, name, owner_id, created_at)

-- API keys
api_keys(id, project_id, name, key_hash, key_prefix,
         rate_limit_rpm, daily_budget_usd, monthly_budget_usd,
         allowed_models text[], expires_at, revoked_at, created_at, last_used_at)

-- Mode 2 (BYOK, later): user's own provider keys, stored encrypted
provider_credentials(id, project_id, provider, encrypted_key, key_nonce, created_at, revoked_at)

-- models and prices
models(id, provider, model_name, alias, input_price_per_1k, output_price_per_1k, active)

-- routing
routes(id, alias, priority, model_id, enabled)

-- semantic cache
cache_entries(id, project_id, model, prompt_hash, embedding vector(768),
              response jsonb, tokens_saved, created_at, expires_at, hits)
-- index: CREATE INDEX ON cache_entries USING hnsw (embedding vector_cosine_ops);
```

### 8.2 ClickHouse

```sql
CREATE TABLE llm_requests (
  request_id      UUID,
  ts              DateTime64(3),
  project_id      String,
  api_key_id      String,
  provider        LowCardinality(String),
  model           LowCardinality(String),
  status_code     UInt16,
  error_type      LowCardinality(String),
  latency_ms      UInt32,
  ttfb_ms         UInt32,          -- time to first byte/token
  prompt_tokens   UInt32,
  completion_tokens UInt32,
  cost_usd        Float64,
  cache_status    LowCardinality(String),  -- miss | exact | semantic
  streamed        UInt8,
  fallback_used   UInt8,
  prompt          String,
  response        String
) ENGINE = MergeTree
PARTITION BY toYYYYMM(ts)
ORDER BY (project_id, ts);
```
Add materialized views for per-minute and per-hour rollups to keep dashboard queries fast.

### 8.3 Redis Keys
```
rl:{key_id}                -> token bucket state (rate limit)
budget:{key_id}:{YYYYMMDD} -> spend counter (daily)
cache:exact:{hash}         -> cached response (TTL)
cb:{provider}              -> circuit breaker state
```

### 8.4 Kafka Topics
```
llm.requests       -> one event per completed request (JSON or Protobuf)
llm.requests.dlq   -> events that failed to be ingested
llm.alerts         -> budget/error alerts (later)
```

---

## 9. API Design

### 9.1 Public (OpenAI-compatible)
```
POST /v1/chat/completions
GET  /v1/models
GET  /v1/usage          # remaining limit + usage summary for the calling ModelGate key
```
Example:
```bash
curl http://localhost:8080/v1/chat/completions \
  -H "Authorization: Bearer mg_live_xxx" \
  -H "Content-Type: application/json" \
  -d '{"model":"smart","messages":[{"role":"user","content":"Explain Kafka simply"}],"stream":true}'
```
Extra response headers: `X-ModelGate-Provider`, `X-ModelGate-Cache: HIT|MISS|SEMANTIC`, `X-ModelGate-Cost`, `X-Request-Id`.

### 9.2 Admin (used by dashboard)
```
POST   /admin/auth/login
GET    /admin/stats/overview?range=24h
GET    /admin/stats/timeseries?metric=latency_p95&range=7d
GET    /admin/stats/models
GET    /admin/logs?q=&model=&status=&from=&to=&cursor=
GET    /admin/logs/{request_id}
GET    /admin/keys            POST /admin/keys            DELETE /admin/keys/{id}
GET    /admin/providers/health
GET    /admin/stream/metrics  (SSE)
```

---

## 10. Suggested Repository Structure

```
modelgate/
├── cmd/
│   ├── gateway/          # main for gateway
│   ├── admin/            # admin API
│   ├── keysvc/           # key service (gRPC)
│   ├── cachesvc/         # cache service (gRPC)
│   └── ingestor/         # kafka → clickhouse
├── internal/
│   ├── auth/
│   ├── ratelimit/
│   ├── budget/
│   ├── cache/
│   ├── router/
│   ├── providers/
│   │   ├── openai/
│   │   ├── gemini/
│   │   └── ollama/
│   ├── events/           # kafka producer/consumer
│   ├── pricing/
│   ├── store/            # sqlc generated + queries
│   └── telemetry/        # prometheus, otel
├── proto/                # .proto files
├── gen/                  # generated gRPC code
├── migrations/
│   ├── postgres/
│   └── clickhouse/
├── web/                  # Next.js dashboard
├── deploy/
│   ├── docker/
│   ├── compose/
│   ├── k8s/
│   └── helm/modelgate/
├── loadtest/             # k6 scripts + results
├── docs/
│   ├── architecture.md
│   ├── api.md
│   ├── adr/              # architecture decision records
│   └── images/
├── scripts/
├── .github/workflows/
├── docker-compose.yml
├── Makefile
├── README.md
└── LICENSE
```

---

## 11. Full Build Plan (8 Weeks, about 10 to 12 hrs/week)

### Week 1: Foundations and a working proxy
- Learn Go basics (tour.golang.org, then build small CLI/HTTP programs)
- Set up repo, Makefile, Docker Compose with Postgres + Redis
- Build a minimal HTTP server that forwards `/v1/chat/completions` to **Ollama** (free)
- Add non-streaming and then **streaming (SSE)** pass-through
- **Deliverable:** `curl` works through your gateway, and the response streams.

### Week 2: Providers, keys and auth
- Provider interface + OpenAI and Gemini adapters
- Postgres migrations for `api_keys`, `models`; `sqlc` setup
- API key creation (CLI first), hashed storage, auth middleware
- Config via env/YAML
- Provider keys read from `.env` (never committed); ModelGate keys issued per user with limits (Mode 1)
- **Deliverable:** only valid ModelGate keys can call; three providers work.

### Week 3: Rate limiting, budgets, caching (exact)
- Redis token-bucket rate limiter (Lua script)
- Cost calculation from token usage and the price table; daily/monthly budget counters
- Exact-match cache in Redis
- Unit tests and the first integration tests (testcontainers)
- `GET /v1/usage` returning remaining rate limit and budget
- **Deliverable:** 429 on spam, budget cap works, repeated prompt returns instantly, a user can see their remaining limit.

### Week 4: Routing, fallback, resilience
- Alias → model routing and fallback chains
- Retries with backoff, timeouts, **circuit breaker**
- Provider health checks
- **Deliverable:** kill one provider and requests still succeed via fallback.

### Week 5: Kafka + ClickHouse pipeline
- Add Redpanda/Kafka to Compose; publish an event per request (async)
- Build the **ingestor** (batching, retries, DLQ)
- ClickHouse tables + materialized rollups
- **Deliverable:** every request appears in ClickHouse within about a second.

### Week 6: Admin API + Dashboard
- Admin API (stats, timeseries, logs, keys) with login
- Next.js dashboard: Overview, Models, Keys, Logs pages; SSE live charts
- Public "Check My Usage" page (paste `mg_` key, see own insights)
- **Deliverable:** dashboard shows live traffic while you run a script.

### Week 7: gRPC split + semantic cache
- Define `.proto` files; extract **Key Service** and **Cache Service**
- Add embeddings (Ollama) + pgvector HNSW index; similarity threshold tuning
- Cache dashboard page (hit rate, money saved)
- **Deliverable:** similar prompts hit the semantic cache; services talk over gRPC.

### Week 8: Kubernetes, observability, polish
- Prometheus metrics on every service; Grafana dashboards; basic OpenTelemetry tracing
- Dockerfiles (multi-stage), Helm chart, deploy to **kind/minikube**
- GitHub Actions: lint, test, build, push images
- **k6 load test**, record results (req/s, p95 latency, overhead vs direct call)
- README, architecture diagram, demo GIF/video, 5-minute walkthrough
- **Deliverable:** public repo with a polished README and benchmark numbers.

> **Tip:** Keep a `docs/adr/` folder and write one short note per big decision ("Why Kafka?", "Why pgvector?"). Interviewers love this.

---

## 12. Testing Strategy

| Type | What | Tools |
|---|---|---|
| Unit | Rate limiter, router, price calculation, adapters | `testing`, `testify` |
| Integration | Gateway + real Redis/Postgres/Kafka | `testcontainers-go` |
| Contract | Provider adapters against recorded responses | `httptest`, fixtures |
| E2E | Dashboard flows | Playwright |
| Load | Throughput, latency, overhead | k6 |
| Chaos | Kill a provider/Redis/Kafka and check graceful behavior | manual scripts, `toxiproxy` |

**Benchmarks to publish:** requests/sec sustained, p50/p95/p99 gateway overhead (ms), cache hit latency vs miss latency, and cost saved in a simulated workload.

---

## 13. Security Checklist
- [ ] ModelGate keys stored as hashes, shown only once
- [ ] `.env` in `.gitignore`; only `.env.example` committed
- [ ] Hard spending cap set on the real provider account as a backup
- [ ] `/v1/usage` rate-limited and returns only that key's data
- [ ] (BYOK later) user provider keys encrypted with AES-256-GCM, master key outside the database
- [ ] Provider keys loaded from env/secrets, never logged
- [ ] TLS in production (reverse proxy or ingress)
- [ ] Cache isolation per project (no cross-tenant leaks)
- [ ] Request size limits and timeouts
- [ ] Prompt/response logging can be turned off or redacted per project
- [ ] Dashboard: password hashing (argon2/bcrypt), JWT expiry, CSRF/CORS configured
- [ ] Dependency scanning (`govulncheck`, `npm audit`, Dependabot)
- [ ] Secrets never committed (use `.env.example`)

---

## 14. Observability of the Gateway Itself
- **Metrics:** request count, latency histogram, in-flight requests, cache hit ratio, provider error rate, circuit breaker state, Kafka producer lag, ingestor lag
- **Logs:** structured JSON (`slog`) with `request_id`
- **Traces:** OpenTelemetry spans for auth, cache, provider call, Kafka publish
- **Alerts (Grafana):** high error rate, provider down, ingestor lag, budget near limit

---

## 15. Deployment Paths
1. **Local:** `docker compose up` (Gateway, Admin, Postgres, Redis, Redpanda, ClickHouse, Web, Prometheus, Grafana)
2. **Kubernetes (local):** `helm install modelgate ./deploy/helm/modelgate` on kind/minikube
3. **Cloud (optional):** a small VM (Oracle free tier, etc.) or a managed K8s; dashboard on Vercel

---

## 16. After Completion: Extensions

### Tier 1: Strong additions
- **Mode 2 / BYOK:** let users store their own provider key (encrypted) and route through ModelGate with their own limits and insights (see Section 4.3)
- **Prompt management:** version prompts, templates, and variables stored in the gateway
- **Guardrails:** block prompt injection patterns, profanity or PII; moderation step before the provider call
- **Smart routing:** pick a model by prompt complexity using a small classifier (uses your ML skills)
- **A/B and shadow testing:** send traffic to two models and compare quality, cost and latency
- **Evaluation module:** run test sets against models, score with LLM-as-judge, show regression charts
- **Alerting:** Slack/Discord/email on budget spikes, error spikes, or provider outage

### Tier 2: Advanced engineering
- **Distributed rate limiting** with sliding window and Redis Cluster
- **Multi-tenant teams and RBAC**, with SSO (Google/GitHub OAuth)
- **Request queueing and priority lanes** (paid vs free users)
- **Async batch API** with a job queue (like OpenAI Batch)
- **Tool/function-calling passthrough** and an **MCP gateway** (route agent tool calls too)
- **Streaming token counting** with `tiktoken`-compatible tokenizers for accurate cost
- **WASM or plugin system** so users can add custom middleware
- **Rust rewrite of the hot path** as a performance experiment (great blog post)

### Tier 3: Product and portfolio
- **Python and JS SDKs** (`pip install modelgate`, `npm i modelgate`)
- **Terraform** module for cloud deploy
- **Cost optimizer page:** "You could save 38% by moving these prompts to a cheaper model"
- **Anomaly detection** on usage (unusual spikes per key)
- **Public demo site** with read-only dashboard and sample traffic generator
- **Blog series / YouTube videos:** "Building an LLM gateway in Go" (fits your educational channel idea)
- **Integrate your own projects** (HealthFy, Jarvis, ThinkTank) so they all run through ModelGate and generate real traffic for the dashboard

---

## 17. How to Present It (Profile and Resume)

**One-line pitch:**
> Built ModelGate, an OpenAI-compatible LLM gateway in Go with semantic caching, provider failover, per-key budgets and a real-time analytics dashboard (Kafka, ClickHouse, Redis, pgvector, Next.js, Kubernetes).

**Resume bullets (fill in real numbers after load testing):**
- Designed and built a Go-based LLM gateway handling **X req/s** with **<Y ms** p95 overhead, supporting streaming, rate limiting and budget enforcement.
- Cut simulated LLM spend by **Z%** using exact and semantic (pgvector) caching.
- Built an event pipeline (Kafka → ClickHouse) powering real-time dashboards over **N million** log rows.
- Implemented circuit breakers and multi-provider failover, maintaining **99.x%** availability under injected provider failures.
- Deployed on Kubernetes with Helm, Prometheus/Grafana monitoring and GitHub Actions CI/CD.

**README must-haves:** architecture diagram, 60-second demo GIF, quick start (`docker compose up`), benchmark table, feature list, design decisions (ADRs), roadmap.

---

## 18. Risks and How to Handle Them

| Risk | Mitigation |
|---|---|
| Too many technologies at once | Modular monolith first; add Kafka, gRPC and K8s in later weeks |
| Provider API costs | Use Ollama locally and Gemini's free tier for development |
| Streaming bugs (partial chunks, disconnects) | Write dedicated tests; handle client cancel with `context` |
| Semantic cache returning wrong answers | High threshold (0.95+), per-project opt-in, TTL, show "cached" badge |
| Scope creep | Finish the MVP checklist before touching Section 16 |
| Burnout with coursework | Keep weekly goals small; each week must end with a demoable result |

---

## 19. Learning Resources (search these)
- **Go:** "A Tour of Go", "Go by Example", "Let's Go" (Alex Edwards)
- **gRPC:** official gRPC Go quickstart, protobuf docs
- **Kafka:** Confluent "Kafka 101", Redpanda docs
- **ClickHouse:** official "Getting Started" + MergeTree docs
- **pgvector:** pgvector README, HNSW index guide
- **Redis:** rate limiting patterns, Lua scripting docs
- **Kubernetes:** "Kubernetes the Hard Way" (later), kind quickstart, Helm docs
- **Observability:** Prometheus docs, Grafana tutorials, OpenTelemetry Go
- **Load testing:** k6 documentation
- **Reference projects to study (not copy):** LiteLLM, Portkey gateway, Helicone, Envoy AI Gateway

---

## 20. Definition of Done (v1.0)
- [ ] `docker compose up` brings the whole system up with seed data
- [ ] OpenAI SDK works by only changing `base_url` and `api_key`
- [ ] Streaming, caching (exact and semantic), rate limit, budgets and failover all demonstrated
- [ ] Dashboard shows live data and logs search
- [ ] Helm chart deploys on kind
- [ ] CI is green; test coverage on core packages is reasonable
- [ ] k6 benchmark report committed in `/loadtest`
- [ ] README with diagram, GIF and benchmark table
- [ ] Tagged release `v1.0.0`

---

*Start small: get one request flowing through your gateway to Ollama on day one. Everything else is added layer by layer.*
