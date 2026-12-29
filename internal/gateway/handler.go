package gateway

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/krish/modelgate/internal/auth"
	"github.com/krish/modelgate/internal/budget"
	"github.com/krish/modelgate/internal/cache"
	"github.com/krish/modelgate/internal/events"
	"github.com/krish/modelgate/internal/pricing"
	"github.com/krish/modelgate/internal/providers"
	"github.com/krish/modelgate/internal/ratelimit"
	"github.com/krish/modelgate/internal/router"
	"github.com/krish/modelgate/internal/telemetry"
)

const (
	maxRequestBodyBytes = 1 << 20 // 1 MB
	defaultCacheTTL     = 10 * time.Minute
)

// Options configures optional gateway middleware and services.
type Options struct {
	AuthStore     auth.KeyStore
	Limiter       ratelimit.Limiter
	Budgets       budget.Tracker
	ExactCache    cache.ExactCache
	SemanticCache cache.SemanticCache
	Pricing       *pricing.Calculator
	Router        *router.Router
	Publisher     events.Publisher
	Metrics       *telemetry.Metrics
	Alerts        events.AlertNotifier
	RedactPII     bool
}

// Handler serves the OpenAI-compatible ModelGate HTTP API.
type Handler struct {
	providers     map[string]providers.Provider
	router        *router.Router
	authStore     auth.KeyStore
	limiter       ratelimit.Limiter
	budgets       budget.Tracker
	exactCache    cache.ExactCache
	semanticCache cache.SemanticCache
	pricing       *pricing.Calculator
	publisher     events.Publisher
	metrics       *telemetry.Metrics
	alerts        events.AlertNotifier
	redactPII     bool
	logger        *slog.Logger
}

// NewHandler creates a new gateway HTTP handler.
func NewHandler(providersMap map[string]providers.Provider, opts Options, logger *slog.Logger) *Handler {
	calc := opts.Pricing
	if calc == nil {
		calc = pricing.NewCalculator()
	}
	rtr := opts.Router
	if rtr == nil {
		rtr = router.New(providersMap)
	}
	pub := opts.Publisher
	if pub == nil {
		pub = events.NoopPublisher{}
	}
	met := opts.Metrics
	if met == nil {
		met = telemetry.NewMetrics()
	}
	return &Handler{
		providers:     providersMap,
		router:        rtr,
		authStore:     opts.AuthStore,
		limiter:       opts.Limiter,
		budgets:       opts.Budgets,
		exactCache:    opts.ExactCache,
		semanticCache: opts.SemanticCache,
		pricing:       calc,
		publisher:     pub,
		metrics:       met,
		alerts:        opts.Alerts,
		redactPII:     opts.RedactPII,
		logger:        logger,
	}
}

// Routes registers all HTTP routes and wraps protected endpoints with auth, request ID, and logging middleware.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.handleHealthz)
	mux.HandleFunc("GET /metrics", h.metrics.Handler())

	v1Mux := http.NewServeMux()
	v1Mux.HandleFunc("GET /v1/models", h.handleModels)
	v1Mux.HandleFunc("GET /v1/usage", h.handleUsage)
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
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-Id")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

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
		{"id": "smart", "object": "model", "owned_by": "modelgate"},
		{"id": "fast", "object": "model", "owned_by": "modelgate"},
		{"id": "cheap", "object": "model", "owned_by": "modelgate"},
		{"id": "gpt-4o", "object": "model", "owned_by": "openai"},
		{"id": "gpt-4o-mini", "object": "model", "owned_by": "openai"},
		{"id": "gemini-3.5-flash-lite", "object": "model", "owned_by": "gemini"},
		{"id": "gemini-2.5-pro", "object": "model", "owned_by": "gemini"},
		{"id": "llama3.2", "object": "model", "owned_by": "ollama"},
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"object": "list",
		"data":   models,
	})
}

func (h *Handler) handleUsage(w http.ResponseWriter, r *http.Request) {
	key, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication_error", "API key required")
		return
	}

	usedRPM := 0
	if h.limiter != nil {
		if u, err := h.limiter.CurrentUsage(r.Context(), key.ID, key.RateLimitRPM); err == nil {
			usedRPM = u
		}
	}

	var bStatus budget.Status
	if h.budgets != nil {
		if s, err := h.budgets.CheckBudget(r.Context(), key.ID, key.DailyBudgetUSD, key.MonthlyBudgetUSD); err == nil {
			bStatus = s
		}
	} else {
		now := time.Now().UTC()
		bStatus = budget.Status{
			DailyBudgetUSD:    key.DailyBudgetUSD,
			RemainingTodayUSD: key.DailyBudgetUSD,
			MonthlyBudgetUSD:  key.MonthlyBudgetUSD,
			ResetsAt:          time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.UTC),
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"key_name":              key.Name,
		"requests_this_minute":  usedRPM,
		"rate_limit_per_minute": key.RateLimitRPM,
		"spent_today_usd":       bStatus.SpentTodayUSD,
		"daily_budget_usd":      key.DailyBudgetUSD,
		"remaining_today_usd":   bStatus.RemainingTodayUSD,
		"spent_this_month_usd":  bStatus.SpentMonthUSD,
		"monthly_budget_usd":    key.MonthlyBudgetUSD,
		"resets_at":             bStatus.ResetsAt.Format(time.RFC3339),
	})
}

func (h *Handler) handleChatCompletions(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	reqID := w.Header().Get("X-Request-Id")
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

	key, hasKey := auth.FromContext(r.Context())
	projectID := auth.DefaultProjectID
	apiKeyID := ""
	if hasKey {
		if key.ProjectID != "" {
			projectID = key.ProjectID
		}
		apiKeyID = key.ID
	}

	promptText := lastUserPrompt(req.Messages)

	if hasKey && req.Model != "" && !key.IsModelAllowed(req.Model) {
		writeError(w, http.StatusForbidden, "model_not_allowed", fmt.Sprintf("Model %q is not allowed for this API key", req.Model))
		h.publishEvent(events.RequestEvent{
			RequestID:   reqID,
			Timestamp:   events.FormatTimestamp(started),
			ProjectID:   projectID,
			APIKeyID:    apiKeyID,
			Model:       req.Model,
			StatusCode:  http.StatusForbidden,
			ErrorType:   "model_not_allowed",
			LatencyMS:   uint32(time.Since(started).Milliseconds()),
			CacheStatus: "miss",
			Prompt:      promptText,
		})
		return
	}

	if hasKey && h.limiter != nil {
		res, err := h.limiter.Allow(r.Context(), key.ID, key.RateLimitRPM)
		if err != nil {
			h.logger.Error("rate_limit_check_failed", "error", err)
		} else if !res.Allowed {
			w.Header().Set("Retry-After", strconv.Itoa(res.RetryAfterSeconds))
			writeError(w, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded; please retry later")
			h.publishEvent(events.RequestEvent{
				RequestID:   reqID,
				Timestamp:   events.FormatTimestamp(started),
				ProjectID:   projectID,
				APIKeyID:    apiKeyID,
				Model:       req.Model,
				StatusCode:  http.StatusTooManyRequests,
				ErrorType:   "rate_limit_exceeded",
				LatencyMS:   uint32(time.Since(started).Milliseconds()),
				CacheStatus: "miss",
				Prompt:      promptText,
			})
			return
		}
	}

	if hasKey && h.budgets != nil {
		bStatus, err := h.budgets.CheckBudget(r.Context(), key.ID, key.DailyBudgetUSD, key.MonthlyBudgetUSD)
		if err != nil {
			h.logger.Error("budget_check_failed", "error", err)
		} else if !bStatus.Allowed {
			writeError(w, http.StatusPaymentRequired, "budget_exceeded", "Daily or monthly budget cap reached")
			h.notifyAlert("budget_exceeded", fmt.Sprintf("Key %s reached budget cap", key.Name))
			h.publishEvent(events.RequestEvent{
				RequestID:   reqID,
				Timestamp:   events.FormatTimestamp(started),
				ProjectID:   projectID,
				APIKeyID:    apiKeyID,
				Model:       req.Model,
				StatusCode:  http.StatusPaymentRequired,
				ErrorType:   "budget_exceeded",
				LatencyMS:   uint32(time.Since(started).Milliseconds()),
				CacheStatus: "miss",
				Prompt:      promptText,
			})
			return
		}
	}

	var cacheKey string
	if cache.IsCacheable(&req) {
		if h.exactCache != nil {
			var err error
			cacheKey, err = cache.BuildExactKey(projectID, &req)
			if err == nil {
				if cached, hit, getErr := h.exactCache.Get(r.Context(), cacheKey); getErr == nil && hit {
					h.metrics.RequestsTotal.Add(1)
					h.metrics.CacheExactHits.Add(1)
					w.Header().Set("X-ModelGate-Provider", "cache")
					w.Header().Set("X-ModelGate-Cache", "HIT")
					w.Header().Set("X-ModelGate-Cost", "0.000000")
					writeJSON(w, http.StatusOK, cached)
					h.publishEvent(events.RequestEvent{
						RequestID:   reqID,
						Timestamp:   events.FormatTimestamp(started),
						ProjectID:   projectID,
						APIKeyID:    apiKeyID,
						Provider:    "cache",
						Model:       req.Model,
						StatusCode:  http.StatusOK,
						LatencyMS:   uint32(time.Since(started).Milliseconds()),
						CacheStatus: "exact",
						Prompt:      promptText,
						Response:    firstChoiceContent(cached),
					})
					return
				}
			}
		}

		if h.semanticCache != nil && promptText != "" {
			if cached, hit, semErr := h.semanticCache.Lookup(r.Context(), projectID, req.Model, promptText); semErr == nil && hit {
				h.metrics.RequestsTotal.Add(1)
				h.metrics.CacheSemanticHits.Add(1)
				w.Header().Set("X-ModelGate-Provider", "semantic-cache")
				w.Header().Set("X-ModelGate-Cache", "SEMANTIC")
				w.Header().Set("X-ModelGate-Cost", "0.000000")
				writeJSON(w, http.StatusOK, cached)
				h.publishEvent(events.RequestEvent{
					RequestID:   reqID,
					Timestamp:   events.FormatTimestamp(started),
					ProjectID:   projectID,
					APIKeyID:    apiKeyID,
					Provider:    "semantic-cache",
					Model:       req.Model,
					StatusCode:  http.StatusOK,
					LatencyMS:   uint32(time.Since(started).Milliseconds()),
					CacheStatus: "semantic",
					Prompt:      promptText,
					Response:    firstChoiceContent(cached),
				})
				return
			}
		}
	}

	h.metrics.RequestsTotal.Add(1)

	if req.Stream {
		h.handleStream(w, r, &req, key, started, reqID, projectID, apiKeyID, promptText)
		return
	}

	res, err := h.router.ExecuteChat(r.Context(), &req)
	if err != nil {
		h.logger.Error("provider_chat_failed", "model", req.Model, "error", err)
		h.metrics.ProviderErrors.Add(1)
		h.notifyAlert("provider_error", fmt.Sprintf("Model %s failed: %v", req.Model, err))
		writeError(w, http.StatusBadGateway, "provider_error", err.Error())
		h.publishEvent(events.RequestEvent{
			RequestID:   reqID,
			Timestamp:   events.FormatTimestamp(started),
			ProjectID:   projectID,
			APIKeyID:    apiKeyID,
			Model:       req.Model,
			StatusCode:  http.StatusBadGateway,
			ErrorType:   "provider_error",
			LatencyMS:   uint32(time.Since(started).Milliseconds()),
			CacheStatus: "miss",
			Prompt:      promptText,
		})
		return
	}

	w.Header().Set("X-ModelGate-Provider", res.ProviderName)
	w.Header().Set("X-ModelGate-Cache", "MISS")
	w.Header().Set("X-ModelGate-Fallback", strconv.FormatBool(res.FallbackUsed))

	var costUSD float64
	var promptTokens, completionTokens uint32
	if res.Response.Usage != nil {
		modelName := res.Model
		if res.Response.Model != "" {
			modelName = res.Response.Model
		}
		promptTokens = uint32(res.Response.Usage.PromptTokens)
		completionTokens = uint32(res.Response.Usage.CompletionTokens)
		costUSD = h.pricing.Calculate(modelName, res.Response.Usage.PromptTokens, res.Response.Usage.CompletionTokens)
	}
	w.Header().Set("X-ModelGate-Cost", fmt.Sprintf("%.6f", costUSD))

	if hasKey && h.budgets != nil && costUSD > 0 {
		if err := h.budgets.RecordSpend(r.Context(), key.ID, costUSD); err != nil {
			h.logger.Error("budget_record_failed", "error", err)
		}
	}

	if h.exactCache != nil && cacheKey != "" {
		if err := h.exactCache.Set(r.Context(), cacheKey, res.Response, defaultCacheTTL); err != nil {
			h.logger.Error("cache_set_failed", "error", err)
		}
	}
	if h.semanticCache != nil && cache.IsCacheable(&req) && promptText != "" {
		go func(pID, mdl, pmt string, rCopy *providers.ChatResponse) {
			sCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = h.semanticCache.Store(sCtx, pID, mdl, pmt, rCopy, 30*time.Minute)
		}(projectID, req.Model, promptText, res.Response)
	}
	h.metrics.RequestLatencyMS.Add(uint64(time.Since(started).Milliseconds()))

	writeJSON(w, http.StatusOK, res.Response)

	var fallbackFlag uint8
	if res.FallbackUsed {
		fallbackFlag = 1
	}
	h.publishEvent(events.RequestEvent{
		RequestID:        reqID,
		Timestamp:        events.FormatTimestamp(started),
		ProjectID:        projectID,
		APIKeyID:         apiKeyID,
		Provider:         res.ProviderName,
		Model:            res.Model,
		StatusCode:       http.StatusOK,
		LatencyMS:        uint32(time.Since(started).Milliseconds()),
		PromptTokens:     promptTokens,
		CompletionTokens: completionTokens,
		CostUSD:          costUSD,
		CacheStatus:      "miss",
		FallbackUsed:     fallbackFlag,
		Prompt:           promptText,
		Response:         firstChoiceContent(res.Response),
	})
}

func (h *Handler) handleStream(w http.ResponseWriter, r *http.Request, req *providers.ChatRequest, key *auth.APIKey, started time.Time, reqID, projectID, apiKeyID, promptText string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "server_error", "Streaming is not supported by this connection")
		return
	}

	res, err := h.router.ExecuteStream(r.Context(), req)
	if err != nil {
		h.logger.Error("provider_stream_failed", "model", req.Model, "error", err)
		writeError(w, http.StatusBadGateway, "provider_error", err.Error())
		h.publishEvent(events.RequestEvent{
			RequestID:   reqID,
			Timestamp:   events.FormatTimestamp(started),
			ProjectID:   projectID,
			APIKeyID:    apiKeyID,
			Model:       req.Model,
			StatusCode:  http.StatusBadGateway,
			ErrorType:   "provider_error",
			LatencyMS:   uint32(time.Since(started).Milliseconds()),
			CacheStatus: "miss",
			Streamed:    1,
			Prompt:      promptText,
		})
		return
	}

	w.Header().Set("X-ModelGate-Provider", res.ProviderName)
	w.Header().Set("X-ModelGate-Cache", "MISS")
	w.Header().Set("X-ModelGate-Fallback", strconv.FormatBool(res.FallbackUsed))
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	var finalUsage *providers.Usage
	var ttfbMS uint32
	for chunk := range res.Chunks {
		if chunk.Err != nil {
			h.logger.Error("stream_chunk_error", "provider", res.ProviderName, "error", chunk.Err)
			return
		}
		if chunk.Done {
			fmt.Fprint(w, "data: [DONE]\n\n")
			flusher.Flush()
			break
		}
		if len(chunk.Data) > 0 {
			if ttfbMS == 0 {
				ttfbMS = uint32(time.Since(started).Milliseconds())
			}
			var probe struct {
				Usage *providers.Usage `json:"usage"`
			}
			if json.Unmarshal(chunk.Data, &probe) == nil && probe.Usage != nil {
				finalUsage = probe.Usage
			}
			fmt.Fprintf(w, "data: %s\n\n", chunk.Data)
			flusher.Flush()
		}
	}

	var costUSD float64
	var promptTokens, completionTokens uint32
	if finalUsage != nil {
		promptTokens = uint32(finalUsage.PromptTokens)
		completionTokens = uint32(finalUsage.CompletionTokens)
		costUSD = h.pricing.Calculate(res.Model, finalUsage.PromptTokens, finalUsage.CompletionTokens)
		if key != nil && h.budgets != nil && costUSD > 0 {
			recCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if err := h.budgets.RecordSpend(recCtx, key.ID, costUSD); err != nil {
				h.logger.Error("stream_budget_record_failed", "error", err)
			}
		}
	}

	var fallbackFlag uint8
	if res.FallbackUsed {
		fallbackFlag = 1
	}
	h.publishEvent(events.RequestEvent{
		RequestID:        reqID,
		Timestamp:        events.FormatTimestamp(started),
		ProjectID:        projectID,
		APIKeyID:         apiKeyID,
		Provider:         res.ProviderName,
		Model:            res.Model,
		StatusCode:       http.StatusOK,
		LatencyMS:        uint32(time.Since(started).Milliseconds()),
		TTFBMS:           ttfbMS,
		PromptTokens:     promptTokens,
		CompletionTokens: completionTokens,
		CostUSD:          costUSD,
		CacheStatus:      "miss",
		Streamed:         1,
		FallbackUsed:     fallbackFlag,
		Prompt:           promptText,
	})
}

func (h *Handler) publishEvent(ev events.RequestEvent) {
	if h.redactPII {
		ev.Prompt = telemetry.RedactPII(ev.Prompt)
		ev.Response = telemetry.RedactPII(ev.Response)
	}
	if h.publisher != nil {
		h.publisher.Publish(ev)
	}
}

func (h *Handler) notifyAlert(alertType, message string) {
	if h.alerts == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		h.alerts.Notify(ctx, alertType, message)
	}()
}

func lastUserPrompt(msgs []providers.Message) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == "user" {
			return msgs[i].Content
		}
	}
	if len(msgs) > 0 {
		return msgs[len(msgs)-1].Content
	}
	return ""
}

func firstChoiceContent(resp *providers.ChatResponse) string {
	if resp == nil || len(resp.Choices) == 0 {
		return ""
	}
	return resp.Choices[0].Message.Content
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
