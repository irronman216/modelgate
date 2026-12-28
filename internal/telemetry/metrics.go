package telemetry

import (
	"fmt"
	"net/http"
	"sync/atomic"
)

// Metrics tracks core Prometheus-compatible counters for the gateway.
type Metrics struct {
	RequestsTotal      atomic.Uint64
	CacheExactHits     atomic.Uint64
	CacheSemanticHits  atomic.Uint64
	ProviderErrors     atomic.Uint64
	RequestLatencyMS   atomic.Uint64
}

// NewMetrics creates a new Metrics collector.
func NewMetrics() *Metrics {
	return &Metrics{}
}

// Handler serves Prometheus text exposition format on /metrics.
func (m *Metrics) Handler() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		fmt.Fprintf(w, "# HELP modelgate_requests_total Total chat completion requests.\n")
		fmt.Fprintf(w, "# TYPE modelgate_requests_total counter\n")
		fmt.Fprintf(w, "modelgate_requests_total %d\n", m.RequestsTotal.Load())

		fmt.Fprintf(w, "# HELP modelgate_cache_hits_total Total cache hits by cache type.\n")
		fmt.Fprintf(w, "# TYPE modelgate_cache_hits_total counter\n")
		fmt.Fprintf(w, "modelgate_cache_hits_total{type=\"exact\"} %d\n", m.CacheExactHits.Load())
		fmt.Fprintf(w, "modelgate_cache_hits_total{type=\"semantic\"} %d\n", m.CacheSemanticHits.Load())

		fmt.Fprintf(w, "# HELP modelgate_provider_errors_total Total upstream provider errors.\n")
		fmt.Fprintf(w, "# TYPE modelgate_provider_errors_total counter\n")
		fmt.Fprintf(w, "modelgate_provider_errors_total %d\n", m.ProviderErrors.Load())

		fmt.Fprintf(w, "# HELP modelgate_request_latency_ms_sum Cumulative request latency in milliseconds.\n")
		fmt.Fprintf(w, "# TYPE modelgate_request_latency_ms_sum counter\n")
		fmt.Fprintf(w, "modelgate_request_latency_ms_sum %d\n", m.RequestLatencyMS.Load())
	}
}
