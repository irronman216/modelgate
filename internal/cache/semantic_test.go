package cache

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/krish/modelgate/internal/providers"
)

type stubEmbedder struct{}

func (stubEmbedder) Embed(_ context.Context, text string) ([]float32, error) {
	lower := strings.ToLower(text)
	if strings.Contains(lower, "kafka") {
		return []float32{0.98, 0.12, 0.05}, nil
	}
	return []float32{0.05, 0.12, 0.98}, nil
}

func TestMemorySemanticCacheSimilarityAndIsolation(t *testing.T) {
	ctx := context.Background()
	sc := NewMemorySemantic(stubEmbedder{}, 0.95)

	resp := &providers.ChatResponse{ID: "sem-1", Model: "llama3.2"}
	if err := sc.Store(ctx, "proj-1", "llama3.2", "Explain Apache Kafka simply", resp, time.Minute); err != nil {
		t.Fatalf("store semantic cache: %v", err)
	}

	// Similar prompt in same project hits
	got, hit, err := sc.Lookup(ctx, "proj-1", "llama3.2", "Can you explain Kafka?")
	if err != nil || !hit || got.ID != "sem-1" {
		t.Fatalf("expected semantic hit, got hit=%v err=%v", hit, err)
	}

	// Different project misses
	_, hitOther, _ := sc.Lookup(ctx, "proj-2", "llama3.2", "Can you explain Kafka?")
	if hitOther {
		t.Fatal("expected semantic miss for different project")
	}

	// Unrelated prompt misses
	_, hitUnrelated, _ := sc.Lookup(ctx, "proj-1", "llama3.2", "What is PostgreSQL?")
	if hitUnrelated {
		t.Fatal("expected semantic miss for unrelated prompt")
	}
}
