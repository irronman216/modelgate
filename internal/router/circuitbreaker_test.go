package router

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/krish/modelgate/internal/providers"
)

func TestCircuitBreakerTransitions(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	cb := NewCircuitBreaker(2, 30*time.Second)
	cb.now = func() time.Time { return now }

	if cb.State("openai") != StateClosed || !cb.Allow("openai") {
		t.Fatal("expected initial circuit to be closed and allow requests")
	}

	cb.RecordFailure("openai")
	if cb.State("openai") != StateClosed {
		t.Fatal("expected circuit to stay closed after 1 failure")
	}

	cb.RecordFailure("openai")
	if cb.State("openai") != StateOpen || cb.Allow("openai") {
		t.Fatal("expected circuit to open after 2 failures and block requests")
	}

	// Advance past cooldown -> half-open allows single probe
	now = now.Add(31 * time.Second)
	if cb.State("openai") != StateHalfOpen {
		t.Fatalf("expected half-open after cooldown, got %s", cb.State("openai"))
	}
	if !cb.Allow("openai") {
		t.Fatal("expected half-open to allow probe request")
	}
	if cb.Allow("openai") {
		t.Fatal("expected second concurrent request to be blocked while probing")
	}

	cb.RecordSuccess("openai")
	if cb.State("openai") != StateClosed {
		t.Fatal("expected circuit to close after probe success")
	}
}

type flakyProvider struct {
	name      string
	failUntil int32
	calls     atomic.Int32
}

func (f *flakyProvider) Name() string                   { return f.name }
func (f *flakyProvider) Health(_ context.Context) error { return nil }
func (f *flakyProvider) Chat(_ context.Context, req *providers.ChatRequest) (*providers.ChatResponse, error) {
	n := f.calls.Add(1)
	if n <= f.failUntil {
		return nil, errors.New("transient error")
	}
	return &providers.ChatResponse{ID: "ok", Model: req.Model}, nil
}
func (f *flakyProvider) ChatStream(_ context.Context, _ *providers.ChatRequest) (<-chan providers.StreamChunk, error) {
	return nil, nil
}

func TestRouterRetriesAndCircuitOpenSkip(t *testing.T) {
	flaky := &flakyProvider{name: "openai", failUntil: 1}
	r := New(map[string]providers.Provider{
		"openai": flaky,
		"gemini": &stubProvider{name: "gemini"},
	}, ResilienceConfig{
		MaxRetries:       1,
		BaseBackoff:      time.Millisecond,
		FailureThreshold: 2,
		Cooldown:         30 * time.Second,
	})

	// 1st call fails once, succeeds on retry
	res, err := r.ExecuteChat(context.Background(), &providers.ChatRequest{
		Model:    "gpt-4o",
		Messages: []providers.Message{{Role: "user", Content: "hi"}},
	})
	if err != nil || res.ProviderName != "openai" || flaky.calls.Load() != 2 {
		t.Fatalf("expected retry to succeed on 2nd attempt, got res=%+v err=%v calls=%d", res, err, flaky.calls.Load())
	}

	// Force circuit open on openai; smart alias should skip openai immediately
	r.Breaker().RecordFailure("openai")
	r.Breaker().RecordFailure("openai")
	prevCalls := flaky.calls.Load()

	res2, err := r.ExecuteChat(context.Background(), &providers.ChatRequest{
		Model:    "smart",
		Messages: []providers.Message{{Role: "user", Content: "hi"}},
	})
	if err != nil || res2.ProviderName != "gemini" || !res2.FallbackUsed {
		t.Fatalf("expected fallback to gemini, got res=%+v err=%v", res2, err)
	}
	if flaky.calls.Load() != prevCalls {
		t.Fatal("expected open circuit to skip calling openai")
	}
}
