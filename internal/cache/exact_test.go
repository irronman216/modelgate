package cache

import (
	"context"
	"testing"
	"time"

	"github.com/krish/modelgate/internal/providers"
)

func TestExactCacheAndKeyIsolation(t *testing.T) {
	ctx := context.Background()
	c := NewMemoryExact()

	req := &providers.ChatRequest{
		Model:    "llama3.2",
		Messages: []providers.Message{{Role: "user", Content: "hello"}},
	}

	k1, err := BuildExactKey("proj-1", req)
	if err != nil {
		t.Fatalf("build key 1: %v", err)
	}
	k2, err := BuildExactKey("proj-2", req)
	if err != nil {
		t.Fatalf("build key 2: %v", err)
	}
	if k1 == k2 {
		t.Fatal("expected different cache keys for different projects")
	}

	resp := &providers.ChatResponse{ID: "chatcmpl-1", Model: "llama3.2"}
	if err := c.Set(ctx, k1, resp, time.Minute); err != nil {
		t.Fatalf("set cache: %v", err)
	}

	got, hit, err := c.Get(ctx, k1)
	if err != nil || !hit || got.ID != "chatcmpl-1" {
		t.Fatalf("expected cache hit for proj-1, got hit=%v err=%v", hit, err)
	}

	_, hit2, _ := c.Get(ctx, k2)
	if hit2 {
		t.Fatal("expected cache miss for proj-2")
	}

	highTemp := 0.8
	if IsCacheable(&providers.ChatRequest{Temperature: &highTemp}) {
		t.Fatal("expected high temperature request not to be cacheable")
	}
}
