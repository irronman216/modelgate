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
	"testing"
	"time"

	"github.com/krish/modelgate/internal/auth"
	"github.com/krish/modelgate/internal/gateway"
	"github.com/krish/modelgate/internal/providers"
	"github.com/krish/modelgate/internal/providers/gemini"
	"github.com/krish/modelgate/internal/providers/ollama"
	"github.com/krish/modelgate/internal/providers/openai"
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
	}, nil, newTestLogger())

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
	}, nil, newTestLogger())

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
	}, nil, newTestLogger())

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
	}, nil, newTestLogger())

	// Test OpenAI route
	reqOA := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{"model":"gpt-4o-mini","messages":[{"role":"user","content":"Hi"}]}`))
	recOA := httptest.NewRecorder()
	h.Routes().ServeHTTP(recOA, reqOA)
	if recOA.Code != http.StatusOK || recOA.Header().Get("X-ModelGate-Provider") != "openai" {
		t.Fatalf("openai route failed: status=%d provider=%q body=%s", recOA.Code, recOA.Header().Get("X-ModelGate-Provider"), recOA.Body.String())
	}

	// Test Gemini route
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
	}, ks, newTestLogger())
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
