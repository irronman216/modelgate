package gateway

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/krish/modelgate/internal/providers"
)

const maxRequestBodyBytes = 1 << 20 // 1 MB

// Handler serves the OpenAI-compatible ModelGate HTTP API.
type Handler struct {
	provider providers.Provider
	logger   *slog.Logger
}

// NewHandler creates a new gateway HTTP handler.
func NewHandler(provider providers.Provider, logger *slog.Logger) *Handler {
	return &Handler{
		provider: provider,
		logger:   logger,
	}
}

// Routes registers all HTTP routes and wraps them with request ID and logging middleware.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.handleHealthz)
	mux.HandleFunc("GET /v1/models", h.handleModels)
	mux.HandleFunc("POST /v1/chat/completions", h.handleChatCompletions)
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
	status := "ok"
	providerStatus := "up"
	httpCode := http.StatusOK

	if err := h.provider.Health(r.Context()); err != nil {
		status = "degraded"
		providerStatus = "down"
		httpCode = http.StatusServiceUnavailable
	}

	writeJSON(w, httpCode, map[string]any{
		"status": status,
		"providers": map[string]string{
			h.provider.Name(): providerStatus,
		},
	})
}

func (h *Handler) handleModels(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"object": "list",
		"data": []map[string]any{
			{
				"id":       "llama3.2",
				"object":   "model",
				"owned_by": h.provider.Name(),
			},
		},
	})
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

	w.Header().Set("X-ModelGate-Provider", h.provider.Name())
	w.Header().Set("X-ModelGate-Cache", "MISS")

	if req.Stream {
		h.handleStream(w, r, &req)
		return
	}

	resp, err := h.provider.Chat(r.Context(), &req)
	if err != nil {
		h.logger.Error("provider_chat_failed", "provider", h.provider.Name(), "error", err)
		writeError(w, http.StatusBadGateway, "provider_error", err.Error())
		return
	}

	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) handleStream(w http.ResponseWriter, r *http.Request, req *providers.ChatRequest) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "server_error", "Streaming is not supported by this connection")
		return
	}

	chunks, err := h.provider.ChatStream(r.Context(), req)
	if err != nil {
		h.logger.Error("provider_stream_failed", "provider", h.provider.Name(), "error", err)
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
			h.logger.Error("stream_chunk_error", "provider", h.provider.Name(), "error", chunk.Err)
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
