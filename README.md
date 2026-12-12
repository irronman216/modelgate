# ModelGate

> One API in front of every AI model. Route, cache, rate-limit, fail over, and watch every token and rupee in real time.

See [MODELGATE_PROJECT_PLAN.md](./MODELGATE_PROJECT_PLAN.md) for the full architecture and 8-week roadmap.

## Quick Start (Week 1)

### Prerequisites
- Go 1.22+
- Docker & Docker Compose
- [Ollama](https://ollama.com) running locally (e.g. `ollama pull llama3.2`)

### Run
1. Copy the example environment file:
   ```bash
   cp .env.example .env
   ```
2. Start PostgreSQL (with `pgvector`) and Redis:
   ```bash
   make up
   ```
3. Run the gateway:
   ```bash
   make run
   ```
4. Test non-streaming and streaming requests:
   ```bash
   curl http://localhost:8080/v1/chat/completions \
     -H "Content-Type: application/json" \
     -d '{"model":"llama3.2","messages":[{"role":"user","content":"Explain Kafka in one sentence"}],"stream":true}'
   ```

### Test
```bash
make test
```
