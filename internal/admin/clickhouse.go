package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// OverviewStats holds top-level gateway metrics for the dashboard overview.
type OverviewStats struct {
	TotalRequests uint64  `json:"total_requests"`
	ErrorRate     float64 `json:"error_rate"`
	P50LatencyMS  float64 `json:"p50_latency_ms"`
	P95LatencyMS  float64 `json:"p95_latency_ms"`
	P99LatencyMS  float64 `json:"p99_latency_ms"`
	TotalCostUSD  float64 `json:"total_cost_usd"`
	CacheHitRate  float64 `json:"cache_hit_rate"`
}

// TimeseriesPoint represents one time-bucketed metric value.
type TimeseriesPoint struct {
	Bucket string  `json:"bucket"`
	Value  float64 `json:"value"`
}

// ModelStat summarizes traffic, latency, and cost for a single provider/model pair.
type ModelStat struct {
	Provider     string  `json:"provider"`
	Model        string  `json:"model"`
	Requests     uint64  `json:"requests"`
	Errors       uint64  `json:"errors"`
	AvgLatencyMS float64 `json:"avg_latency_ms"`
	TotalCostUSD float64 `json:"total_cost_usd"`
}

// LogEntry represents a single request row from ClickHouse.
type LogEntry struct {
	RequestID        string  `json:"request_id"`
	Timestamp        string  `json:"ts"`
	ProjectID        string  `json:"project_id"`
	APIKeyID         string  `json:"api_key_id"`
	Provider         string  `json:"provider"`
	Model            string  `json:"model"`
	StatusCode       uint16  `json:"status_code"`
	ErrorType        string  `json:"error_type"`
	LatencyMS        uint32  `json:"latency_ms"`
	TTFBMS           uint32  `json:"ttfb_ms"`
	PromptTokens     uint32  `json:"prompt_tokens"`
	CompletionTokens uint32  `json:"completion_tokens"`
	CostUSD          float64 `json:"cost_usd"`
	CacheStatus      string  `json:"cache_status"`
	Streamed         uint8   `json:"streamed"`
	FallbackUsed     uint8   `json:"fallback_used"`
	Prompt           string  `json:"prompt"`
	Response         string  `json:"response"`
}

// LogFilter specifies query filters for the logs explorer.
type LogFilter struct {
	Query  string
	Model  string
	Status string
	From   string
	To     string
	Offset int
	Limit  int
}

// AnalyticsStore defines read queries against ClickHouse analytics.
type AnalyticsStore interface {
	GetOverview(ctx context.Context, rangeStr string) (OverviewStats, error)
	GetTimeseries(ctx context.Context, metric, rangeStr string) ([]TimeseriesPoint, error)
	GetModelStats(ctx context.Context, rangeStr string) ([]ModelStat, error)
	QueryLogs(ctx context.Context, filter LogFilter) ([]LogEntry, error)
	GetLogByID(ctx context.Context, requestID string) (*LogEntry, error)
}

// ClickHouseReader queries ClickHouse over its HTTP JSON interface.
type ClickHouseReader struct {
	baseURL    string
	database   string
	httpClient *http.Client
}

// NewClickHouseReader creates a ClickHouseReader for the given HTTP endpoint and database.
func NewClickHouseReader(baseURL, database string) *ClickHouseReader {
	if strings.TrimSpace(database) == "" {
		database = "modelgate"
	}
	return &ClickHouseReader{
		baseURL:  strings.TrimRight(baseURL, "/"),
		database: database,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

func (c *ClickHouseReader) queryJSON(ctx context.Context, sql string, out any) error {
	endpoint := fmt.Sprintf("%s/?query=%s", c.baseURL, url.QueryEscape(sql+" FORMAT JSON"))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("clickhouse error %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return fmt.Errorf("decode clickhouse envelope: %w", err)
	}
	return json.Unmarshal(envelope.Data, out)
}

func intervalExpr(rangeStr string) string {
	switch strings.ToLower(strings.TrimSpace(rangeStr)) {
	case "1h":
		return "INTERVAL 1 HOUR"
	case "7d":
		return "INTERVAL 7 DAY"
	case "30d":
		return "INTERVAL 30 DAY"
	default:
		return "INTERVAL 24 HOUR"
	}
}

func escapeSQLString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return strings.ReplaceAll(s, `'`, `\'`)
}

// GetOverview returns aggregated gateway stats for the requested time window.
func (c *ClickHouseReader) GetOverview(ctx context.Context, rangeStr string) (OverviewStats, error) {
	sql := fmt.Sprintf(`
		SELECT
			count() AS total_requests,
			if(count() = 0, 0, countIf(status_code >= 400) / count()) AS error_rate,
			if(count() = 0, 0, quantile(0.50)(latency_ms)) AS p50_latency_ms,
			if(count() = 0, 0, quantile(0.95)(latency_ms)) AS p95_latency_ms,
			if(count() = 0, 0, quantile(0.99)(latency_ms)) AS p99_latency_ms,
			coalesce(sum(cost_usd), 0) AS total_cost_usd,
			if(count() = 0, 0, countIf(cache_status != 'miss') / count()) AS cache_hit_rate
		FROM %s.llm_requests
		WHERE ts >= now() - %s
	`, c.database, intervalExpr(rangeStr))

	var rows []OverviewStats
	if err := c.queryJSON(ctx, sql, &rows); err != nil {
		return OverviewStats{}, err
	}
	if len(rows) == 0 {
		return OverviewStats{}, nil
	}
	return rows[0], nil
}

// GetTimeseries returns time-bucketed metrics for the requested metric and window.
func (c *ClickHouseReader) GetTimeseries(ctx context.Context, metric, rangeStr string) ([]TimeseriesPoint, error) {
	agg := "count()"
	switch strings.ToLower(strings.TrimSpace(metric)) {
	case "latency_p95":
		agg = "quantile(0.95)(latency_ms)"
	case "cost_usd":
		agg = "sum(cost_usd)"
	case "error_rate":
		agg = "if(count() = 0, 0, countIf(status_code >= 400) / count())"
	}

	bucketFn := "toStartOfHour(ts)"
	if strings.ToLower(strings.TrimSpace(rangeStr)) == "1h" {
		bucketFn = "toStartOfMinute(ts)"
	}

	sql := fmt.Sprintf(`
		SELECT
			formatDateTime(%s, '%%Y-%%m-%%dT%%H:%%i:%%SZ') AS bucket,
			%s AS value
		FROM %s.llm_requests
		WHERE ts >= now() - %s
		GROUP BY bucket
		ORDER BY bucket ASC
	`, bucketFn, agg, c.database, intervalExpr(rangeStr))

	var rows []TimeseriesPoint
	if err := c.queryJSON(ctx, sql, &rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// GetModelStats returns per-model request, error, latency, and cost totals.
func (c *ClickHouseReader) GetModelStats(ctx context.Context, rangeStr string) ([]ModelStat, error) {
	sql := fmt.Sprintf(`
		SELECT
			provider,
			model,
			count() AS requests,
			countIf(status_code >= 400) AS errors,
			avg(latency_ms) AS avg_latency_ms,
			sum(cost_usd) AS total_cost_usd
		FROM %s.llm_requests
		WHERE ts >= now() - %s
		GROUP BY provider, model
		ORDER BY requests DESC
	`, c.database, intervalExpr(rangeStr))

	var rows []ModelStat
	if err := c.queryJSON(ctx, sql, &rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// QueryLogs returns filtered request logs ordered newest first.
func (c *ClickHouseReader) QueryLogs(ctx context.Context, filter LogFilter) ([]LogEntry, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	var where []string
	if filter.Model != "" {
		where = append(where, fmt.Sprintf("model = '%s'", escapeSQLString(filter.Model)))
	}
	if filter.Status != "" {
		if code, err := strconv.Atoi(filter.Status); err == nil {
			where = append(where, fmt.Sprintf("status_code = %d", code))
		}
	}
	if filter.Query != "" {
		q := escapeSQLString(filter.Query)
		where = append(where, fmt.Sprintf("(positionCaseInsensitive(prompt, '%s') > 0 OR positionCaseInsensitive(response, '%s') > 0 OR request_id = '%s')", q, q, q))
	}
	if filter.From != "" {
		where = append(where, fmt.Sprintf("ts >= parseDateTime64BestEffort('%s')", escapeSQLString(filter.From)))
	}
	if filter.To != "" {
		where = append(where, fmt.Sprintf("ts <= parseDateTime64BestEffort('%s')", escapeSQLString(filter.To)))
	}

	whereClause := ""
	if len(where) > 0 {
		whereClause = "WHERE " + strings.Join(where, " AND ")
	}

	sql := fmt.Sprintf(`
		SELECT
			request_id, toString(ts) AS ts, project_id, api_key_id, provider, model,
			status_code, error_type, latency_ms, ttfb_ms, prompt_tokens, completion_tokens,
			cost_usd, cache_status, streamed, fallback_used, prompt, response
		FROM %s.llm_requests
		%s
		ORDER BY ts DESC
		LIMIT %d OFFSET %d
	`, c.database, whereClause, limit, offset)

	var rows []LogEntry
	if err := c.queryJSON(ctx, sql, &rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// GetLogByID fetches a single request log by request_id.
func (c *ClickHouseReader) GetLogByID(ctx context.Context, requestID string) (*LogEntry, error) {
	sql := fmt.Sprintf(`
		SELECT
			request_id, toString(ts) AS ts, project_id, api_key_id, provider, model,
			status_code, error_type, latency_ms, ttfb_ms, prompt_tokens, completion_tokens,
			cost_usd, cache_status, streamed, fallback_used, prompt, response
		FROM %s.llm_requests
		WHERE request_id = '%s'
		LIMIT 1
	`, c.database, escapeSQLString(requestID))

	var rows []LogEntry
	if err := c.queryJSON(ctx, sql, &rows); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}
