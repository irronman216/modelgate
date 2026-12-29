# ADR 001: Modular Monolith First, gRPC Split Later

## Context
ModelGate needs auth, rate limiting, budget enforcement, caching, routing, and provider adapters. Starting with 6 separate microservices from day one adds deployment and debugging overhead without improving early velocity.

## Decision
Build the gateway as a modular Go monolith (`cmd/gateway` with clean `internal/` packages behind interfaces like `auth.KeyStore`, `ratelimit.Limiter`, `cache.ExactCache`, and `router.Router`), and define `proto/modelgate.proto` for extracting `KeyService` and `CacheService` over gRPC as scale requires.

## Consequences
- Single binary for local dev (`make run`) and simple Compose startup.
- Clean package boundaries allow extracting gRPC services without rewriting gateway logic.
