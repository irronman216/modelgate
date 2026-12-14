package events

import "time"

// RequestEvent represents one completed LLM gateway request for ClickHouse analytics.
type RequestEvent struct {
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

// FormatTimestamp formats a time.Time for ClickHouse DateTime64(3, 'UTC').
func FormatTimestamp(t time.Time) string {
	return t.UTC().Format("2006-01-02 15:04:05.000")
}

// Publisher emits RequestEvent records asynchronously without blocking HTTP responses.
type Publisher interface {
	Publish(ev RequestEvent)
	Close() error
}

// NoopPublisher discards events when Kafka is not configured.
type NoopPublisher struct{}

// Publish is a no-op.
func (NoopPublisher) Publish(_ RequestEvent) {}

// Close is a no-op.
func (NoopPublisher) Close() error { return nil }
