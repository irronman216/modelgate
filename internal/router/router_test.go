package router

import (
	"context"
	"errors"
	"testing"

	"github.com/krish/modelgate/internal/providers"
)

type stubProvider struct {
	name string
	err  error
	resp *providers.ChatResponse
}

func (s *stubProvider) Name() string { return s.name }
func (s *stubProvider) Health(_ context.Context) error {
	return s.err
}
func (s *stubProvider) Chat(_ context.Context, req *providers.ChatRequest) (*providers.ChatResponse, error) {
	if s.err != nil {
		return nil, s.err
	}
	if s.resp != nil {
		return s.resp, nil
	}
	return &providers.ChatResponse{ID: "resp-" + s.name, Model: req.Model}, nil
}
func (s *stubProvider) ChatStream(_ context.Context, _ *providers.ChatRequest) (<-chan providers.StreamChunk, error) {
	if s.err != nil {
		return nil, s.err
	}
	ch := make(chan providers.StreamChunk, 1)
	ch <- providers.StreamChunk{Done: true}
	close(ch)
	return ch, nil
}

func TestAliasResolutionAndFallback(t *testing.T) {
	r := New(map[string]providers.Provider{
		"openai": &stubProvider{name: "openai", err: errors.New("openai down")},
		"gemini": &stubProvider{name: "gemini"},
		"ollama": &stubProvider{name: "ollama"},
	})

	res, err := r.ExecuteChat(context.Background(), &providers.ChatRequest{
		Model:    "smart",
		Messages: []providers.Message{{Role: "user", Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("expected fallback to succeed, got err: %v", err)
	}
	if res.ProviderName != "gemini" || res.Model != "gemini-2.5-pro" || !res.FallbackUsed {
		t.Fatalf("unexpected fallback result: %+v", res)
	}
}
