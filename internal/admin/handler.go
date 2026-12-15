package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/krish/modelgate/internal/auth"
)

// Options configures the Admin API HTTP handler.
type Options struct {
	AdminEmail     string
	AdminPassword  string
	JWTSecret      string
	GatewayURL     string
	Analytics      AnalyticsStore
	KeyStore       auth.KeyStore
	StreamInterval time.Duration
}

// Handler serves the /admin/* REST and SSE endpoints for the ModelGate dashboard.
type Handler struct {
	opts       Options
	httpClient *http.Client
	logger     *slog.Logger
}

// NewHandler creates a new Admin API Handler.
func NewHandler(opts Options, logger *slog.Logger) *Handler {
	if opts.StreamInterval <= 0 {
		opts.StreamInterval = 2 * time.Second
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{
		opts: opts,
		httpClient: &http.Client{
			Timeout: 5 * time.Second,
		},
		logger: logger,
	}
}

// Routes registers all /admin/* endpoints with CORS and JWT auth middleware.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /admin/auth/login", h.handleLogin)

	protected := http.NewServeMux()
	protected.HandleFunc("GET /admin/stats/overview", h.handleOverview)
	protected.HandleFunc("GET /admin/stats/timeseries", h.handleTimeseries)
	protected.HandleFunc("GET /admin/stats/models", h.handleModelStats)
	protected.HandleFunc("GET /admin/logs", h.handleLogs)
	protected.HandleFunc("GET /admin/logs/{request_id}", h.handleLogByID)
	protected.HandleFunc("GET /admin/keys", h.handleListKeys)
	protected.HandleFunc("POST /admin/keys", h.handleCreateKey)
	protected.HandleFunc("DELETE /admin/keys/{id}", h.handleRevokeKey)
	protected.HandleFunc("GET /admin/providers/health", h.handleProvidersHealth)
	protected.HandleFunc("GET /admin/stream/metrics", h.handleStreamMetrics)

	mux.Handle("/admin/", AuthMiddleware(h.opts.JWTSecret)(protected))
	return withCORS(mux)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON request body")
		return
	}
	if strings.TrimSpace(body.Email) != h.opts.AdminEmail || body.Password != h.opts.AdminPassword {
		writeError(w, http.StatusUnauthorized, "Invalid email or password")
		return
	}

	token, exp, err := SignToken(h.opts.AdminEmail, "admin", h.opts.JWTSecret, 24*time.Hour)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to issue token")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"token":      token,
		"expires_at": exp.Format(time.RFC3339),
		"user": map[string]string{
			"email": h.opts.AdminEmail,
			"role":  "admin",
		},
	})
}

func (h *Handler) handleOverview(w http.ResponseWriter, r *http.Request) {
	if h.opts.Analytics == nil {
		writeError(w, http.StatusServiceUnavailable, "Analytics store not configured")
		return
	}
	rangeStr := r.URL.Query().Get("range")
	stats, err := h.opts.Analytics.GetOverview(r.Context(), rangeStr)
	if err != nil {
		h.logger.Error("overview_query_failed", "error", err)
		writeError(w, http.StatusBadGateway, "Failed to query overview stats")
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (h *Handler) handleTimeseries(w http.ResponseWriter, r *http.Request) {
	if h.opts.Analytics == nil {
		writeError(w, http.StatusServiceUnavailable, "Analytics store not configured")
		return
	}
	metric := r.URL.Query().Get("metric")
	rangeStr := r.URL.Query().Get("range")
	points, err := h.opts.Analytics.GetTimeseries(r.Context(), metric, rangeStr)
	if err != nil {
		h.logger.Error("timeseries_query_failed", "error", err)
		writeError(w, http.StatusBadGateway, "Failed to query timeseries")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"metric": metric,
		"range":  rangeStr,
		"data":   points,
	})
}

func (h *Handler) handleModelStats(w http.ResponseWriter, r *http.Request) {
	if h.opts.Analytics == nil {
		writeError(w, http.StatusServiceUnavailable, "Analytics store not configured")
		return
	}
	rangeStr := r.URL.Query().Get("range")
	stats, err := h.opts.Analytics.GetModelStats(r.Context(), rangeStr)
	if err != nil {
		h.logger.Error("model_stats_query_failed", "error", err)
		writeError(w, http.StatusBadGateway, "Failed to query model stats")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": stats,
	})
}

func (h *Handler) handleLogs(w http.ResponseWriter, r *http.Request) {
	if h.opts.Analytics == nil {
		writeError(w, http.StatusServiceUnavailable, "Analytics store not configured")
		return
	}
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("cursor"))
	limit, _ := strconv.Atoi(q.Get("limit"))

	entries, err := h.opts.Analytics.QueryLogs(r.Context(), LogFilter{
		Query:  q.Get("q"),
		Model:  q.Get("model"),
		Status: q.Get("status"),
		From:   q.Get("from"),
		To:     q.Get("to"),
		Offset: offset,
		Limit:  limit,
	})
	if err != nil {
		h.logger.Error("logs_query_failed", "error", err)
		writeError(w, http.StatusBadGateway, "Failed to query logs")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data":        entries,
		"next_cursor": offset + len(entries),
	})
}

func (h *Handler) handleLogByID(w http.ResponseWriter, r *http.Request) {
	if h.opts.Analytics == nil {
		writeError(w, http.StatusServiceUnavailable, "Analytics store not configured")
		return
	}
	reqID := r.PathValue("request_id")
	entry, err := h.opts.Analytics.GetLogByID(r.Context(), reqID)
	if err != nil {
		h.logger.Error("log_detail_query_failed", "error", err)
		writeError(w, http.StatusBadGateway, "Failed to query log")
		return
	}
	if entry == nil {
		writeError(w, http.StatusNotFound, "Log entry not found")
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func (h *Handler) handleListKeys(w http.ResponseWriter, r *http.Request) {
	if h.opts.KeyStore == nil {
		writeError(w, http.StatusServiceUnavailable, "Key store not configured")
		return
	}
	keys, err := h.opts.KeyStore.ListKeys(r.Context())
	if err != nil {
		h.logger.Error("list_keys_failed", "error", err)
		writeError(w, http.StatusInternalServerError, "Failed to list API keys")
		return
	}

	type keyView struct {
		ID               string     `json:"id"`
		ProjectID        string     `json:"project_id"`
		Name             string     `json:"name"`
		KeyPrefix        string     `json:"key_prefix"`
		RateLimitRPM     int        `json:"rate_limit_rpm"`
		DailyBudgetUSD   float64    `json:"daily_budget_usd"`
		MonthlyBudgetUSD float64    `json:"monthly_budget_usd"`
		AllowedModels    []string   `json:"allowed_models"`
		RevokedAt        *time.Time `json:"revoked_at,omitempty"`
		CreatedAt        time.Time  `json:"created_at"`
		LastUsedAt       *time.Time `json:"last_used_at,omitempty"`
	}

	out := make([]keyView, 0, len(keys))
	for _, k := range keys {
		out = append(out, keyView{
			ID:               k.ID,
			ProjectID:        k.ProjectID,
			Name:             k.Name,
			KeyPrefix:        k.KeyPrefix,
			RateLimitRPM:     k.RateLimitRPM,
			DailyBudgetUSD:   k.DailyBudgetUSD,
			MonthlyBudgetUSD: k.MonthlyBudgetUSD,
			AllowedModels:    k.AllowedModels,
			RevokedAt:        k.RevokedAt,
			CreatedAt:        k.CreatedAt,
			LastUsedAt:       k.LastUsedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

func (h *Handler) handleCreateKey(w http.ResponseWriter, r *http.Request) {
	if h.opts.KeyStore == nil {
		writeError(w, http.StatusServiceUnavailable, "Key store not configured")
		return
	}
	var body struct {
		Name             string   `json:"name"`
		RateLimitRPM     int      `json:"rate_limit_rpm"`
		DailyBudgetUSD   float64  `json:"daily_budget_usd"`
		MonthlyBudgetUSD float64  `json:"monthly_budget_usd"`
		AllowedModels    []string `json:"allowed_models"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON request body")
		return
	}
	if strings.TrimSpace(body.Name) == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	if body.RateLimitRPM <= 0 {
		body.RateLimitRPM = 60
	}
	if body.DailyBudgetUSD <= 0 {
		body.DailyBudgetUSD = 5.0
	}
	if body.MonthlyBudgetUSD <= 0 {
		body.MonthlyBudgetUSD = 50.0
	}

	rawKey, keyHash, keyPrefix, err := auth.GenerateKey()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to generate key")
		return
	}

	created, err := h.opts.KeyStore.CreateKey(r.Context(), auth.CreateKeyParams{
		ProjectID:        auth.DefaultProjectID,
		Name:             strings.TrimSpace(body.Name),
		KeyHash:          keyHash,
		KeyPrefix:        keyPrefix,
		RateLimitRPM:     body.RateLimitRPM,
		DailyBudgetUSD:   body.DailyBudgetUSD,
		MonthlyBudgetUSD: body.MonthlyBudgetUSD,
		AllowedModels:    body.AllowedModels,
	})
	if err != nil {
		h.logger.Error("create_key_failed", "error", err)
		writeError(w, http.StatusInternalServerError, "Failed to create API key")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"id":                 created.ID,
		"name":               created.Name,
		"key":                rawKey,
		"key_prefix":         created.KeyPrefix,
		"rate_limit_rpm":     created.RateLimitRPM,
		"daily_budget_usd":   created.DailyBudgetUSD,
		"monthly_budget_usd": created.MonthlyBudgetUSD,
		"allowed_models":     created.AllowedModels,
	})
}

func (h *Handler) handleRevokeKey(w http.ResponseWriter, r *http.Request) {
	if h.opts.KeyStore == nil {
		writeError(w, http.StatusServiceUnavailable, "Key store not configured")
		return
	}
	id := r.PathValue("id")
	if err := h.opts.KeyStore.RevokeKey(r.Context(), id); err != nil {
		if errors.Is(err, auth.ErrKeyNotFound) {
			writeError(w, http.StatusNotFound, "API key not found")
			return
		}
		h.logger.Error("revoke_key_failed", "error", err)
		writeError(w, http.StatusInternalServerError, "Failed to revoke API key")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked", "id": id})
}

func (h *Handler) handleProvidersHealth(w http.ResponseWriter, r *http.Request) {
	if h.opts.GatewayURL == "" {
		writeJSON(w, http.StatusOK, map[string]any{"status": "unknown", "providers": map[string]string{}})
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, h.opts.GatewayURL+"/healthz", nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to build health request")
		return
	}
	resp, err := h.httpClient.Do(req)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"status":    "unreachable",
			"providers": map[string]string{},
		})
		return
	}
	defer resp.Body.Close()

	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadGateway, "Invalid gateway health response")
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func (h *Handler) handleStreamMetrics(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "Streaming is not supported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	sendSnapshot := func() {
		if h.opts.Analytics == nil {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		stats, err := h.opts.Analytics.GetOverview(ctx, "1h")
		if err != nil {
			return
		}
		encoded, err := json.Marshal(stats)
		if err != nil {
			return
		}
		fmt.Fprintf(w, "data: %s\n\n", encoded)
		flusher.Flush()
	}

	sendSnapshot()
	ticker := time.NewTicker(h.opts.StreamInterval)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			sendSnapshot()
		}
	}
}
