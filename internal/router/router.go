package router

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/krish/modelgate/internal/providers"
)

// Target identifies a concrete provider and model pair in a routing chain.
type Target struct {
	Provider string
	Model    string
}

// RouteResult holds the response and metadata from a routed non-streaming call.
type RouteResult struct {
	ProviderName string
	Model        string
	FallbackUsed bool
	Response     *providers.ChatResponse
}

// StreamResult holds the stream channel and metadata from a routed streaming call.
type StreamResult struct {
	ProviderName string
	Model        string
	FallbackUsed bool
	Chunks       <-chan providers.StreamChunk
}

// ResilienceConfig configures retries and circuit breaking on the Router.
type ResilienceConfig struct {
	MaxRetries       int
	BaseBackoff      time.Duration
	FailureThreshold int
	Cooldown         time.Duration
}

// Router resolves model aliases, executes requests with fallback, and applies resilience policies.
type Router struct {
	providers   map[string]providers.Provider
	aliases     map[string][]Target
	breaker     *CircuitBreaker
	maxRetries  int
	baseBackoff time.Duration
}

// New creates a Router with default model alias chains (smart, fast, cheap) and resilience defaults.
func New(providersMap map[string]providers.Provider, cfg ...ResilienceConfig) *Router {
	rc := ResilienceConfig{
		MaxRetries:       1,
		BaseBackoff:      100 * time.Millisecond,
		FailureThreshold: 3,
		Cooldown:         30 * time.Second,
	}
	if len(cfg) > 0 {
		c := cfg[0]
		if c.MaxRetries >= 0 {
			rc.MaxRetries = c.MaxRetries
		}
		if c.BaseBackoff > 0 {
			rc.BaseBackoff = c.BaseBackoff
		}
		if c.FailureThreshold > 0 {
			rc.FailureThreshold = c.FailureThreshold
		}
		if c.Cooldown > 0 {
			rc.Cooldown = c.Cooldown
		}
	}

	return &Router{
		providers: providersMap,
		aliases: map[string][]Target{
			"smart": {
				{Provider: "openai", Model: "gpt-4o"},
				{Provider: "gemini", Model: "gemini-2.5-pro"},
				{Provider: "ollama", Model: "llama3.2"},
			},
			"fast": {
				{Provider: "openai", Model: "gpt-4o-mini"},
				{Provider: "gemini", Model: "gemini-3.5-flash-lite"},
				{Provider: "ollama", Model: "llama3.2"},
			},
			"cheap": {
				{Provider: "ollama", Model: "llama3.2"},
				{Provider: "gemini", Model: "gemini-3.5-flash-lite"},
				{Provider: "openai", Model: "gpt-4o-mini"},
			},
		},
		breaker:     NewCircuitBreaker(rc.FailureThreshold, rc.Cooldown),
		maxRetries:  rc.MaxRetries,
		baseBackoff: rc.BaseBackoff,
	}
}

// Breaker returns the router's per-provider CircuitBreaker.
func (r *Router) Breaker() *CircuitBreaker {
	return r.breaker
}

// SetAlias overrides or defines a custom alias fallback chain.
func (r *Router) SetAlias(alias string, targets []Target) {
	r.aliases[strings.ToLower(strings.TrimSpace(alias))] = targets
}

// Resolve returns the ordered list of available targets for a model or alias.
func (r *Router) Resolve(model string) []Target {
	key := strings.ToLower(strings.TrimSpace(model))
	if chain, ok := r.aliases[key]; ok {
		var out []Target
		for _, t := range chain {
			if _, exists := r.providers[t.Provider]; exists {
				out = append(out, t)
			}
		}
		return out
	}

	primary := InferProvider(model)
	if _, exists := r.providers[primary]; !exists {
		return nil
	}
	return []Target{{Provider: primary, Model: model}}
}

// InferProvider maps a concrete model name to its provider name.
func InferProvider(model string) string {
	m := strings.ToLower(strings.TrimSpace(model))
	switch {
	case strings.HasPrefix(m, "gpt-"), strings.HasPrefix(m, "o1"), strings.HasPrefix(m, "o3"), strings.HasPrefix(m, "o4"):
		return "openai"
	case strings.HasPrefix(m, "gemini-"):
		return "gemini"
	default:
		return "ollama"
	}
}

// ExecuteChat routes a non-streaming request through the resolved fallback chain with retries and circuit breaking.
func (r *Router) ExecuteChat(ctx context.Context, req *providers.ChatRequest) (*RouteResult, error) {
	targets := r.Resolve(req.Model)
	if len(targets) == 0 {
		return nil, fmt.Errorf("no provider configured for model %q", req.Model)
	}

	var errs []error
	for i, target := range targets {
		if !r.breaker.Allow(target.Provider) {
			errs = append(errs, fmt.Errorf("%s/%s: circuit open", target.Provider, target.Model))
			continue
		}

		p := r.providers[target.Provider]
		attemptReq := *req
		attemptReq.Model = target.Model

		resp, err := r.callWithRetry(ctx, func() (*providers.ChatResponse, error) {
			return p.Chat(ctx, &attemptReq)
		})
		if err == nil {
			r.breaker.RecordSuccess(target.Provider)
			return &RouteResult{
				ProviderName: target.Provider,
				Model:        target.Model,
				FallbackUsed: i > 0,
				Response:     resp,
			}, nil
		}

		r.breaker.RecordFailure(target.Provider)
		errs = append(errs, fmt.Errorf("%s/%s: %w", target.Provider, target.Model, err))
		if ctx.Err() != nil {
			break
		}
	}

	return nil, fmt.Errorf("all providers failed: %w", errors.Join(errs...))
}

// ExecuteStream opens a streaming request through the resolved fallback chain with retries and circuit breaking.
func (r *Router) ExecuteStream(ctx context.Context, req *providers.ChatRequest) (*StreamResult, error) {
	targets := r.Resolve(req.Model)
	if len(targets) == 0 {
		return nil, fmt.Errorf("no provider configured for model %q", req.Model)
	}

	var errs []error
	for i, target := range targets {
		if !r.breaker.Allow(target.Provider) {
			errs = append(errs, fmt.Errorf("%s/%s: circuit open", target.Provider, target.Model))
			continue
		}

		p := r.providers[target.Provider]
		attemptReq := *req
		attemptReq.Model = target.Model

		chunks, err := r.callStreamWithRetry(ctx, func() (<-chan providers.StreamChunk, error) {
			return p.ChatStream(ctx, &attemptReq)
		})
		if err == nil {
			r.breaker.RecordSuccess(target.Provider)
			return &StreamResult{
				ProviderName: target.Provider,
				Model:        target.Model,
				FallbackUsed: i > 0,
				Chunks:       chunks,
			}, nil
		}

		r.breaker.RecordFailure(target.Provider)
		errs = append(errs, fmt.Errorf("%s/%s: %w", target.Provider, target.Model, err))
		if ctx.Err() != nil {
			break
		}
	}

	return nil, fmt.Errorf("all providers failed: %w", errors.Join(errs...))
}

func (r *Router) callWithRetry(ctx context.Context, fn func() (*providers.ChatResponse, error)) (*providers.ChatResponse, error) {
	var lastErr error
	for attempt := 0; attempt <= r.maxRetries; attempt++ {
		resp, err := fn()
		if err == nil {
			return resp, nil
		}
		lastErr = err
		if attempt == r.maxRetries || ctx.Err() != nil {
			break
		}
		backoff := r.baseBackoff * (1 << attempt)
		select {
		case <-time.After(backoff):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return nil, lastErr
}

func (r *Router) callStreamWithRetry(ctx context.Context, fn func() (<-chan providers.StreamChunk, error)) (<-chan providers.StreamChunk, error) {
	var lastErr error
	for attempt := 0; attempt <= r.maxRetries; attempt++ {
		chunks, err := fn()
		if err == nil {
			return chunks, nil
		}
		lastErr = err
		if attempt == r.maxRetries || ctx.Err() != nil {
			break
		}
		backoff := r.baseBackoff * (1 << attempt)
		select {
		case <-time.After(backoff):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return nil, lastErr
}
