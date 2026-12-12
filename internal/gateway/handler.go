package gateway

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/krish/modelgate/internal/auth"
	"github.com/krish/modelgate/internal/providers"
)

const maxRequestBodyBytes = 1 << 20 // 1 MB

// Handler serves the OpenAI-compatible ModelGate HTTP API.
type Handler struct {
	providers map[string]providers.Provider
	authStore auth.KeyStore
	logger    *slog.Logger
}

// NewHandler creates a new gateway HTTP handler.
// If authStore is non-nil, /v1/* endpoints require a valid ModelGate Bearer key.
func NewHandler(providersMap map[string]providers.Provider, authStore auth.KeyStore, logger *slog.Logger) *Handler {
	return &Handler{
		providers: providersMap,
		authStore: authStore,
		logger:    logger,
	}
}

// Routes registers all HTTP routes and wraps protected endpoints with auth, request ID, and logging middleware.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.handleHealthz)

	v1Mux := http.NewServeMux()
	v1Mux.HandleFunc("GET /v1/models", h.handleModels)
	v1Mux.HandleFunc("POST /v1/chat/completions", h.handleChatCompletions)

	var v1Handler http.Handler = v1Mux
	if h.authStore != nil {
		v1Handler = auth.Middleware(h.authStore, 5*time.Second)(v1Mux)
	}
	mux.Handle("/v1/", v1Handler)

	return h.withMiddleware(mux)
}

func (h *Handler) withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		reqID := r.Header.Get("X-Request-Id")
		if reqID == "" {
			reqID = newRequestID()
		}
		w.Header().Set("X-Request-Id", reqID)

		rw := &statusResponseWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rw, r)

		h.logger.Info("http_request",
			"request_id", reqID,
			"method", r.Method,
			"path", r.URL.Path,
			"status", rw.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

func (h *Handler) handleHealthz(w http.ResponseWriter, r *http.Request) {
	providerStatuses := make(map[string]string, len(h.providers))
	anyUp := false
	for name, p := range h.providers {
		if err := p.Health(r.Context()); err != nil {
			providerStatuses[name] = "down"
		} else {
			providerStatuses[name] = "up"
			anyUp = true
		}
	}

	status := "ok"
	httpCode := http.StatusOK
	if len(h.providers) > 0 && !anyUp {
		status = "degraded"
		httpCode = http.StatusServiceUnavailable
	}

	writeJSON(w, httpCode, map[string]any{
		"status":    status,
		"providers": providerStatuses,
	})
}

func (h *Handler) handleModels(w http.ResponseWriter, r *http.Request) {
	models := []map[string]any{
		{"id": "gpt-4o", "object": "model", "owned_by": "openai"},
		{"id": "gpt-4o-mini", "object": "model", "owned_by": "openai"},
		{"id": "gemini-2.5-flash", "object": "model", "owned_by": "gemini"},
		{"id": "gemini-2.5-pro", "object": "model", "owned_by": "gemini"},
		{"id": "llama3.2", "object": "model", "owned_by": "ollama"},
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"object": "list",
		"data":   models,
	})
}

func (h *Handler) selectProvider(model string) (providers.Provider, bool) {
	m := strings.ToLower(strings.TrimSpace(model))
	var target string
	switch {
	case strings.HasPrefix(m, "gpt-"), strings.HasPrefix(m, "o1"), strings.HasPrefix(m, "o3"), strings.HasPrefix(m, "o4"):
		target = "openai"
	case strings.HasPrefix(m, "gemini-"):
		target = "gemini"
	default:
		target = "ollama"
	}
	p, ok := h.providers[target]
	return p, ok
}

func (h *Handler) handleChatCompletions(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)

	var req providers.ChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request_error", "Invalid JSON request body")
		return
	}
	if len(req.Messages) == 0 {
		writeError(w, http.StatusBadRequest, "invalid_request_error", "messages must not be empty")
		return
	}

	if key, ok := auth.FromContext(r.Context()); ok && req.Model != "" {
		if !key.IsModelAllowed(req.Model) {
			writeError(w, http.StatusForbidden, "model_not_allowed", fmt.Sprintf("Model %q is not allowed for this API key", req.Model))
			return
		}
	}

	provider, ok := h.selectProvider(req.Model)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request_error", fmt.Sprintf("No provider configured for model %q", req.Model))
		return
	}

	w.Header().Set("X-ModelGate-Provider", provider.Name())
	w.Header().Set("X-ModelGate-Cache", "MISS")

	if req.Stream {
		h.handleStream(w, r, provider, &req)
		return
	}

	resp, err := provider.Chat(r.Context(), &req)
	if err != nil {
		h.logger.Error("provider_chat_failed", "provider", provider.Name(), "error", err)
		writeError(w, http.StatusBadGateway, "provider_error", err.Error())
		return
	}

	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) handleStream(w http.ResponseWriter, r *http.Request, provider providers.Provider, req *providers.ChatRequest) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "server_error", "Streaming is not supported by this connection")
		return
	}

	chunks, err := provider.ChatStream(r.Context(), req)
	if err != nil {
		h.logger.Error("provider_stream_failed", "provider", provider.Name(), "error", err)
		writeError(w, http.StatusBadGateway, "provider_error", err.Error())
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	for chunk := range chunks {
		if chunk.Err != nil {
			h.logger.Error("stream_chunk_error", "provider", provider.Name(), "error", chunk.Err)
			return
		}
		if chunk.Done {
			fmt.Fprint(w, "data: [DONE]\n\n")
			flusher.Flush()
			return
		}
		if len(chunk.Data) > 0 {
			fmt.Fprintf(w, "data: %s\n\n", chunk.Data)
			flusher.Flush()
		}
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, errType, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{
			"message": message,
			"type":    errType,
		},
	})
}

func newRequestID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("req_%d", time.Now().UnixNano())
	}
	return "req_" + hex.EncodeToString(b[:])
}

type statusResponseWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusResponseWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// Flush delegates to the underlying http.Flusher so SSE streaming works through the logging wrapper.
func (w *statusResponseWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}
