package gateway_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/krish/modelgate/internal/auth"
	"github.com/krish/modelgate/internal/budget"
	"github.com/krish/modelgate/internal/cache"
	"github.com/krish/modelgate/internal/events"
	"github.com/krish/modelgate/internal/gateway"
	"github.com/krish/modelgate/internal/providers"
	"github.com/krish/modelgate/internal/providers/gemini"
	"github.com/krish/modelgate/internal/providers/ollama"
	"github.com/krish/modelgate/internal/providers/openai"
	"github.com/krish/modelgate/internal/ratelimit"
)

func newTestLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

type mockKeyStore struct {
	keys map[string]*auth.APIKey
}

func (m *mockKeyStore) GetKeyByHash(_ context.Context, keyHash string) (*auth.APIKey, error) {
	k, ok := m.keys[keyHash]
	if !ok {
		return nil, auth.ErrKeyNotFound
	}
	return k, nil
}

func (m *mockKeyStore) CreateKey(_ context.Context, _ auth.CreateKeyParams) (*auth.APIKey, error) {
	return nil, nil
}

func (m *mockKeyStore) ListKeys(_ context.Context) ([]auth.APIKey, error) {
	return nil, nil
}

func (m *mockKeyStore) RevokeKey(_ context.Context, _ string) error {
	return nil
}

func (m *mockKeyStore) TouchLastUsed(_ context.Context, _ string) error {
	return nil
}

func TestHealthz(t *testing.T) {
	mockOllama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"models":[]}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer mockOllama.Close()

	h := gateway.NewHandler(map[string]providers.Provider{
		"ollama": ollama.New(mockOllama.URL, "llama3.2"),
	}, gateway.Options{}, newTestLogger())

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	h.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Header().Get("X-Request-Id") == "" {
		t.Fatal("expected X-Request-Id header")
	}
}

func TestChatCompletionsNonStreaming(t *testing.T) {
	mockOllama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"chatcmpl-1",
			"object":"chat.completion",
			"created":1700000000,
			"model":"llama3.2",
			"choices":[{"index":0,"message":{"role":"assistant","content":"Hello from Ollama"},"finish_reason":"stop"}],
			"usage":{"prompt_tokens":5,"completion_tokens":3,"total_tokens":8}
		}`))
	}))
	defer mockOllama.Close()

	h := gateway.NewHandler(map[string]providers.Provider{
		"ollama": ollama.New(mockOllama.URL, "llama3.2"),
	}, gateway.Options{}, newTestLogger())

	body := bytes.NewBufferString(`{"model":"llama3.2","messages":[{"role":"user","content":"Hi"}]}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", body)
	rec := httptest.NewRecorder()
	h.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("X-ModelGate-Provider"); got != "ollama" {
		t.Fatalf("expected X-ModelGate-Provider=ollama, got %q", got)
	}
	if got := rec.Header().Get("X-ModelGate-Cache"); got != "MISS" {
		t.Fatalf("expected X-ModelGate-Cache=MISS, got %q", got)
	}
}

func TestChatCompletionsStreaming(t *testing.T) {
	mockOllama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"id\":\"chatcmpl-1\",\"choices\":[{\"delta\":{\"content\":\"Hello\"}}]}\n\n")
		flusher.Flush()
		fmt.Fprint(w, "data: [DONE]\n\n")
		flusher.Flush()
	}))
	defer mockOllama.Close()

	h := gateway.NewHandler(map[string]providers.Provider{
		"ollama": ollama.New(mockOllama.URL, "llama3.2"),
	}, gateway.Options{}, newTestLogger())

	body := bytes.NewBufferString(`{"model":"llama3.2","messages":[{"role":"user","content":"Hi"}],"stream":true}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", body)
	rec := httptest.NewRecorder()
	h.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	got := rec.Body.String()
	if !strings.Contains(got, `"content":"Hello"`) || !strings.Contains(got, "data: [DONE]") {
		t.Fatalf("unexpected stream output: %s", got)
	}
}

func TestOpenAIAndGeminiRouting(t *testing.T) {
	mockOpenAI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-test" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"chatcmpl-oa","object":"chat.completion","model":"gpt-4o-mini","choices":[{"index":0,"message":{"role":"assistant","content":"Hi from OpenAI"},"finish_reason":"stop"}]}`))
	}))
	defer mockOpenAI.Close()

	mockGemini := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-goog-api-key") != "gem-test" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"Hi from Gemini"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":4,"candidatesTokenCount":3,"totalTokenCount":7}}`))
	}))
	defer mockGemini.Close()

	h := gateway.NewHandler(map[string]providers.Provider{
		"openai": openai.New("sk-test", mockOpenAI.URL),
		"gemini": gemini.New("gem-test", mockGemini.URL),
	}, gateway.Options{}, newTestLogger())

	reqOA := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{"model":"gpt-4o-mini","messages":[{"role":"user","content":"Hi"}]}`))
	recOA := httptest.NewRecorder()
	h.Routes().ServeHTTP(recOA, reqOA)
	if recOA.Code != http.StatusOK || recOA.Header().Get("X-ModelGate-Provider") != "openai" {
		t.Fatalf("openai route failed: status=%d provider=%q body=%s", recOA.Code, recOA.Header().Get("X-ModelGate-Provider"), recOA.Body.String())
	}

	reqGem := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{"model":"gemini-2.5-flash","messages":[{"role":"user","content":"Hi"}]}`))
	recGem := httptest.NewRecorder()
	h.Routes().ServeHTTP(recGem, reqGem)
	if recGem.Code != http.StatusOK || recGem.Header().Get("X-ModelGate-Provider") != "gemini" {
		t.Fatalf("gemini route failed: status=%d provider=%q body=%s", recGem.Code, recGem.Header().Get("X-ModelGate-Provider"), recGem.Body.String())
	}

	var gemResp providers.ChatResponse
	if err := json.Unmarshal(recGem.Body.Bytes(), &gemResp); err != nil {
		t.Fatalf("decode gemini response: %v", err)
	}
	if len(gemResp.Choices) != 1 || gemResp.Choices[0].Message.Content != "Hi from Gemini" {
		t.Fatalf("unexpected gemini choices: %+v", gemResp.Choices)
	}
}

func TestAuthMiddlewareAndAllowedModels(t *testing.T) {
	rawKey, keyHash, prefix, err := auth.GenerateKey()
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	revokedAt := time.Now().Add(-time.Minute)
	revokedRaw, revokedHash, revokedPrefix, _ := auth.GenerateKey()

	ks := &mockKeyStore{
		keys: map[string]*auth.APIKey{
			keyHash: {
				ID:            "key-1",
				ProjectID:     auth.DefaultProjectID,
				Name:          "Test Key",
				KeyHash:       keyHash,
				KeyPrefix:     prefix,
				AllowedModels: []string{"llama3.2"},
			},
			revokedHash: {
				ID:        "key-2",
				ProjectID: auth.DefaultProjectID,
				Name:      "Revoked Key",
				KeyHash:   revokedHash,
				KeyPrefix: revokedPrefix,
				RevokedAt: &revokedAt,
			},
		},
	}

	mockOllama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"chatcmpl-1","object":"chat.completion","model":"llama3.2","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))
	}))
	defer mockOllama.Close()

	h := gateway.NewHandler(map[string]providers.Provider{
		"ollama": ollama.New(mockOllama.URL, "llama3.2"),
	}, gateway.Options{AuthStore: ks}, newTestLogger())
	routes := h.Routes()

	// 1. Missing Authorization header -> 401
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{"model":"llama3.2","messages":[{"role":"user","content":"Hi"}]}`))
	rec := httptest.NewRecorder()
	routes.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for missing key, got %d", rec.Code)
	}

	// 2. Provider sk- key rejected in Mode 1 -> 401
	req = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{"model":"llama3.2","messages":[{"role":"user","content":"Hi"}]}`))
	req.Header.Set("Authorization", "Bearer sk-real-provider-key")
	rec = httptest.NewRecorder()
	routes.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for sk- key, got %d", rec.Code)
	}

	// 3. Revoked key -> 401
	req = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{"model":"llama3.2","messages":[{"role":"user","content":"Hi"}]}`))
	req.Header.Set("Authorization", "Bearer "+revokedRaw)
	rec = httptest.NewRecorder()
	routes.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for revoked key, got %d", rec.Code)
	}

	// 4. Disallowed model -> 403
	req = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{"model":"gpt-4o","messages":[{"role":"user","content":"Hi"}]}`))
	req.Header.Set("Authorization", "Bearer "+rawKey)
	rec = httptest.NewRecorder()
	routes.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for disallowed model, got %d", rec.Code)
	}

	// 5. Valid key and allowed model -> 200
	req = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{"model":"llama3.2","messages":[{"role":"user","content":"Hi"}]}`))
	req.Header.Set("Authorization", "Bearer "+rawKey)
	rec = httptest.NewRecorder()
	routes.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid key, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestRateLimitBudgetCacheAndUsage(t *testing.T) {
	rawKey, keyHash, prefix, _ := auth.GenerateKey()
	ks := &mockKeyStore{
		keys: map[string]*auth.APIKey{
			keyHash: {
				ID:               "key-rl",
				ProjectID:        auth.DefaultProjectID,
				Name:             "Friend 1",
				KeyHash:          keyHash,
				KeyPrefix:        prefix,
				RateLimitRPM:     2,
				DailyBudgetUSD:   0.001,
				MonthlyBudgetUSD: 1.0,
			},
		},
	}

	var providerCalls atomic.Int32
	mockOpenAI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"chatcmpl-1",
			"object":"chat.completion",
			"model":"gpt-4o-mini",
			"choices":[{"index":0,"message":{"role":"assistant","content":"cached answer"},"finish_reason":"stop"}],
			"usage":{"prompt_tokens":1000,"completion_tokens":500,"total_tokens":1500}
		}`))
	}))
	defer mockOpenAI.Close()

	h := gateway.NewHandler(map[string]providers.Provider{
		"openai": openai.New("sk-test", mockOpenAI.URL),
	}, gateway.Options{
		AuthStore:  ks,
		Limiter:    ratelimit.NewMemory(),
		Budgets:    budget.NewMemory(),
		ExactCache: cache.NewMemoryExact(),
	}, newTestLogger())
	routes := h.Routes()

	payload := `{"model":"gpt-4o-mini","messages":[{"role":"user","content":"hello"}]}`

	// 1st request: cache MISS, calls provider, records $0.00045
	req1 := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(payload))
	req1.Header.Set("Authorization", "Bearer "+rawKey)
	rec1 := httptest.NewRecorder()
	routes.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK || rec1.Header().Get("X-ModelGate-Cache") != "MISS" {
		t.Fatalf("expected 200 MISS on 1st call, got %d cache=%q", rec1.Code, rec1.Header().Get("X-ModelGate-Cache"))
	}

	// 2nd request: cache HIT, providerCalls remains 1
	req2 := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(payload))
	req2.Header.Set("Authorization", "Bearer "+rawKey)
	rec2 := httptest.NewRecorder()
	routes.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK || rec2.Header().Get("X-ModelGate-Cache") != "HIT" {
		t.Fatalf("expected 200 HIT on 2nd call, got %d cache=%q", rec2.Code, rec2.Header().Get("X-ModelGate-Cache"))
	}
	if providerCalls.Load() != 1 {
		t.Fatalf("expected provider to be called once due to cache hit, got %d", providerCalls.Load())
	}

	// 3rd request: exceeds 2 RPM rate limit -> 429 + Retry-After
	req3 := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(payload))
	req3.Header.Set("Authorization", "Bearer "+rawKey)
	rec3 := httptest.NewRecorder()
	routes.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusTooManyRequests || rec3.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 with Retry-After, got %d retry=%q", rec3.Code, rec3.Header().Get("Retry-After"))
	}

	// Check GET /v1/usage
	reqUsage := httptest.NewRequest(http.MethodGet, "/v1/usage", nil)
	reqUsage.Header.Set("Authorization", "Bearer "+rawKey)
	recUsage := httptest.NewRecorder()
	routes.ServeHTTP(recUsage, reqUsage)
	if recUsage.Code != http.StatusOK {
		t.Fatalf("expected 200 from /v1/usage, got %d", recUsage.Code)
	}
	var usageResp map[string]any
	if err := json.Unmarshal(recUsage.Body.Bytes(), &usageResp); err != nil {
		t.Fatalf("decode usage: %v", err)
	}
	if usageResp["key_name"] != "Friend 1" {
		t.Fatalf("unexpected key_name: %v", usageResp["key_name"])
	}
}

func TestGatewayAliasFallbackOnProviderOutage(t *testing.T) {
	mockOpenAI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"openai outage"}`))
	}))
	defer mockOpenAI.Close()

	mockGemini := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"Fallback Gemini answer"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":5,"totalTokenCount":15}}`))
	}))
	defer mockGemini.Close()

	h := gateway.NewHandler(map[string]providers.Provider{
		"openai": openai.New("sk-test", mockOpenAI.URL),
		"gemini": gemini.New("gem-test", mockGemini.URL),
	}, gateway.Options{}, newTestLogger())

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{"model":"fast","messages":[{"role":"user","content":"Hi"}]}`))
	rec := httptest.NewRecorder()
	h.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 via fallback, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-ModelGate-Provider") != "gemini" {
		t.Fatalf("expected X-ModelGate-Provider=gemini, got %q", rec.Header().Get("X-ModelGate-Provider"))
	}
	if rec.Header().Get("X-ModelGate-Fallback") != "true" {
		t.Fatalf("expected X-ModelGate-Fallback=true, got %q", rec.Header().Get("X-ModelGate-Fallback"))
	}
}

type mockPublisher struct {
	events []events.RequestEvent
}

func (m *mockPublisher) Publish(ev events.RequestEvent) {
	m.events = append(m.events, ev)
}
func (m *mockPublisher) Close() error { return nil }

func TestGatewayPublishesRequestEvents(t *testing.T) {
	mockOllama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"chatcmpl-1","object":"chat.completion","model":"llama3.2","choices":[{"index":0,"message":{"role":"assistant","content":"hi there"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":2,"total_tokens":12}}`))
	}))
	defer mockOllama.Close()

	pub := &mockPublisher{}
	h := gateway.NewHandler(map[string]providers.Provider{
		"ollama": ollama.New(mockOllama.URL, "llama3.2"),
	}, gateway.Options{Publisher: pub}, newTestLogger())

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{"model":"llama3.2","messages":[{"role":"user","content":"hello"}]}`))
	rec := httptest.NewRecorder()
	h.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if len(pub.events) != 1 {
		t.Fatalf("expected 1 published event, got %d", len(pub.events))
	}
	ev := pub.events[0]
	if ev.Provider != "ollama" || ev.PromptTokens != 10 || ev.CompletionTokens != 2 || ev.Response != "hi there" {
		t.Fatalf("unexpected event payload: %+v", ev)
	}
}

func TestGatewayCORSPreflight(t *testing.T) {
	h := gateway.NewHandler(map[string]providers.Provider{}, gateway.Options{}, newTestLogger())
	req := httptest.NewRequest(http.MethodOptions, "/v1/usage", nil)
	rec := httptest.NewRecorder()

	h.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for OPTIONS preflight, got %d", rec.Code)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("expected CORS Allow-Origin *, got %q", rec.Header().Get("Access-Control-Allow-Origin"))
	}
}

func TestGatewayMetricsEndpoint(t *testing.T) {
	h := gateway.NewHandler(map[string]providers.Provider{}, gateway.Options{}, newTestLogger())
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()

	h.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 from /metrics, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "modelgate_requests_total") {
		t.Fatalf("expected prometheus counter in /metrics output, got %s", rec.Body.String())
	}
}
