package events

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type mockDLQ struct {
	mu      sync.Mutex
	entries []string
}

func (m *mockDLQ) WriteDLQ(_ context.Context, raw []byte, reason string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries = append(m.entries, reason+"::"+string(raw))
	return nil
}

func TestBatchProcessorFlushAndDLQ(t *testing.T) {
	var receivedBody string
	var receivedQuery string
	chServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedQuery = r.URL.Query().Get("query")
		b, _ := io.ReadAll(r.Body)
		receivedBody = string(b)
		w.WriteHeader(http.StatusOK)
	}))
	defer chServer.Close()

	sink := NewClickHouseSink(chServer.URL, "modelgate")
	dlq := &mockDLQ{}
	bp := NewBatchProcessor(sink, dlq, 2, slog.New(slog.NewJSONHandler(io.Discard, nil)))

	ctx := context.Background()

	// Malformed JSON goes straight to DLQ
	if err := bp.Add(ctx, []byte(`{not-json`)); err != nil {
		t.Fatalf("unexpected error on malformed event: %v", err)
	}
	if len(dlq.entries) != 1 {
		t.Fatalf("expected 1 DLQ entry for malformed JSON, got %d", len(dlq.entries))
	}

	// Add 2 valid events -> triggers batch flush
	ev1 := `{"request_id":"req_1","ts":"2026-12-14 22:00:00.000","project_id":"p1","provider":"ollama","model":"llama3.2","status_code":200}`
	ev2 := `{"request_id":"req_2","ts":"2026-12-14 22:00:01.000","project_id":"p1","provider":"openai","model":"gpt-4o","status_code":200}`

	if err := bp.Add(ctx, []byte(ev1)); err != nil {
		t.Fatalf("add ev1 failed: %v", err)
	}
	if err := bp.Add(ctx, []byte(ev2)); err != nil {
		t.Fatalf("add ev2 failed: %v", err)
	}

	if !strings.Contains(receivedQuery, "INSERT INTO modelgate.llm_requests FORMAT JSONEachRow") {
		t.Fatalf("unexpected clickhouse query: %q", receivedQuery)
	}
	if !strings.Contains(receivedBody, "req_1") || !strings.Contains(receivedBody, "req_2") {
		t.Fatalf("expected both events in NDJSON body, got: %s", receivedBody)
	}
}

func TestBatchProcessorRoutesFailedSinkToDLQ(t *testing.T) {
	chServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("clickhouse unavailable"))
	}))
	defer chServer.Close()

	sink := NewClickHouseSink(chServer.URL, "modelgate")
	sink.maxRetries = 1
	dlq := &mockDLQ{}
	bp := NewBatchProcessor(sink, dlq, 1, slog.New(slog.NewJSONHandler(io.Discard, nil)))

	ev := `{"request_id":"req_fail","ts":"2026-12-14 22:00:00.000","project_id":"p1","provider":"ollama","model":"llama3.2","status_code":200}`
	err := bp.Add(context.Background(), []byte(ev))
	if err == nil {
		t.Fatal("expected error when ClickHouse fails")
	}
	if len(dlq.entries) != 1 || !strings.Contains(dlq.entries[0], "req_fail") {
		t.Fatalf("expected failed batch event in DLQ, got %+v", dlq.entries)
	}
}
