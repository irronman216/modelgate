package admin_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/krish/modelgate/internal/admin"
	"github.com/krish/modelgate/internal/auth"
)

type mockAnalytics struct{}

func (m *mockAnalytics) GetOverview(_ context.Context, _ string) (admin.OverviewStats, error) {
	return admin.OverviewStats{
		TotalRequests: 42,
		ErrorRate:     0.05,
		P50LatencyMS:  120,
		P95LatencyMS:  450,
		P99LatencyMS:  800,
		TotalCostUSD:  1.23,
		CacheHitRate:  0.25,
	}, nil
}

func (m *mockAnalytics) GetTimeseries(_ context.Context, _, _ string) ([]admin.TimeseriesPoint, error) {
	return []admin.TimeseriesPoint{{Bucket: "2026-12-15T10:00:00Z", Value: 42}}, nil
}

func (m *mockAnalytics) GetModelStats(_ context.Context, _ string) ([]admin.ModelStat, error) {
	return []admin.ModelStat{{Provider: "openai", Model: "gpt-4o-mini", Requests: 42, TotalCostUSD: 1.23}}, nil
}

func (m *mockAnalytics) QueryLogs(_ context.Context, _ admin.LogFilter) ([]admin.LogEntry, error) {
	return []admin.LogEntry{{RequestID: "req_1", Model: "gpt-4o-mini", StatusCode: 200}}, nil
}

func (m *mockAnalytics) GetLogByID(_ context.Context, id string) (*admin.LogEntry, error) {
	if id == "missing" {
		return nil, nil
	}
	return &admin.LogEntry{RequestID: id, Model: "gpt-4o-mini", StatusCode: 200}, nil
}

type mockKeyStore struct {
	keys    []auth.APIKey
	revoked string
}

func (m *mockKeyStore) GetKeyByHash(_ context.Context, _ string) (*auth.APIKey, error) {
	return nil, auth.ErrKeyNotFound
}

func (m *mockKeyStore) CreateKey(_ context.Context, p auth.CreateKeyParams) (*auth.APIKey, error) {
	k := auth.APIKey{
		ID:               "key-123",
		ProjectID:        p.ProjectID,
		Name:             p.Name,
		KeyHash:          p.KeyHash,
		KeyPrefix:        p.KeyPrefix,
		RateLimitRPM:     p.RateLimitRPM,
		DailyBudgetUSD:   p.DailyBudgetUSD,
		MonthlyBudgetUSD: p.MonthlyBudgetUSD,
		AllowedModels:    p.AllowedModels,
		CreatedAt:        time.Now(),
	}
	m.keys = append(m.keys, k)
	return &k, nil
}

func (m *mockKeyStore) ListKeys(_ context.Context) ([]auth.APIKey, error) {
	return m.keys, nil
}

func (m *mockKeyStore) RevokeKey(_ context.Context, id string) error {
	m.revoked = id
	return nil
}

func (m *mockKeyStore) TouchLastUsed(_ context.Context, _ string) error {
	return nil
}

func TestAdminLoginAndEndpoints(t *testing.T) {
	mockGW := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","providers":{"ollama":"up"}}`))
	}))
	defer mockGW.Close()

	ks := &mockKeyStore{}
	h := admin.NewHandler(admin.Options{
		AdminEmail:     "admin@modelgate.local",
		AdminPassword:  "secret",
		JWTSecret:      "test-secret",
		GatewayURL:     mockGW.URL,
		Analytics:      &mockAnalytics{},
		KeyStore:       ks,
		StreamInterval: 50 * time.Millisecond,
	}, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	routes := h.Routes()

	// 1. Unauthenticated request rejected
	reqUnauth := httptest.NewRequest(http.MethodGet, "/admin/stats/overview", nil)
	recUnauth := httptest.NewRecorder()
	routes.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", recUnauth.Code)
	}

	// 2. Login returns JWT
	reqLogin := httptest.NewRequest(http.MethodPost, "/admin/auth/login", bytes.NewBufferString(`{"email":"admin@modelgate.local","password":"secret"}`))
	recLogin := httptest.NewRecorder()
	routes.ServeHTTP(recLogin, reqLogin)
	if recLogin.Code != http.StatusOK {
		t.Fatalf("expected 200 on login, got %d: %s", recLogin.Code, recLogin.Body.String())
	}
	var loginResp struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(recLogin.Body.Bytes(), &loginResp); err != nil || loginResp.Token == "" {
		t.Fatalf("expected token in login response, got %s", recLogin.Body.String())
	}

	// 3. Overview stats
	reqOverview := httptest.NewRequest(http.MethodGet, "/admin/stats/overview?range=24h", nil)
	reqOverview.Header.Set("Authorization", "Bearer "+loginResp.Token)
	recOverview := httptest.NewRecorder()
	routes.ServeHTTP(recOverview, reqOverview)
	if recOverview.Code != http.StatusOK || !strings.Contains(recOverview.Body.String(), `"total_requests":42`) {
		t.Fatalf("unexpected overview response: %d %s", recOverview.Code, recOverview.Body.String())
	}

	// 4. Create, list, and revoke key
	reqCreate := httptest.NewRequest(http.MethodPost, "/admin/keys", bytes.NewBufferString(`{"name":"Demo App","rate_limit_rpm":30}`))
	reqCreate.Header.Set("Authorization", "Bearer "+loginResp.Token)
	recCreate := httptest.NewRecorder()
	routes.ServeHTTP(recCreate, reqCreate)
	if recCreate.Code != http.StatusCreated || !strings.Contains(recCreate.Body.String(), `"mg_live_`) {
		t.Fatalf("expected created mg_live_ key, got %d %s", recCreate.Code, recCreate.Body.String())
	}

	reqDel := httptest.NewRequest(http.MethodDelete, "/admin/keys/key-123", nil)
	reqDel.Header.Set("Authorization", "Bearer "+loginResp.Token)
	recDel := httptest.NewRecorder()
	routes.ServeHTTP(recDel, reqDel)
	if recDel.Code != http.StatusOK || ks.revoked != "key-123" {
		t.Fatalf("expected key-123 revoked, got %d revoked=%q", recDel.Code, ks.revoked)
	}

	// 5. Provider health
	reqHealth := httptest.NewRequest(http.MethodGet, "/admin/providers/health", nil)
	reqHealth.Header.Set("Authorization", "Bearer "+loginResp.Token)
	recHealth := httptest.NewRecorder()
	routes.ServeHTTP(recHealth, reqHealth)
	if recHealth.Code != http.StatusOK || !strings.Contains(recHealth.Body.String(), `"ollama":"up"`) {
		t.Fatalf("unexpected health response: %d %s", recHealth.Code, recHealth.Body.String())
	}

	// 6. SSE stream emits initial metrics event
	ctx, cancel := context.WithCancel(context.Background())
	reqSSE := httptest.NewRequest(http.MethodGet, "/admin/stream/metrics?token="+loginResp.Token, nil).WithContext(ctx)
	recSSE := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		routes.ServeHTTP(recSSE, reqSSE)
		close(done)
	}()
	time.Sleep(30 * time.Millisecond)
	cancel()
	<-done
	if !strings.Contains(recSSE.Body.String(), `"total_requests":42`) {
		t.Fatalf("expected SSE metrics data, got %s", recSSE.Body.String())
	}
}
