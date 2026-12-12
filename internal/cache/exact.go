package cache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/krish/modelgate/internal/providers"
)

const maxCacheableTemperature = 0.2

// ExactCache stores and retrieves exact-match chat completion responses.
type ExactCache interface {
	Get(ctx context.Context, key string) (*providers.ChatResponse, bool, error)
	Set(ctx context.Context, key string, resp *providers.ChatResponse, ttl time.Duration) error
}

// IsCacheable reports whether a request is eligible for exact-match caching.
func IsCacheable(req *providers.ChatRequest) bool {
	if req.Stream {
		return false
	}
	if req.Temperature != nil && *req.Temperature > maxCacheableTemperature {
		return false
	}
	return true
}

// BuildExactKey computes a project-namespaced Redis key for an exact-match request.
func BuildExactKey(projectID string, req *providers.ChatRequest) (string, error) {
	payload, err := json.Marshal(struct {
		ProjectID   string              `json:"project_id"`
		Model       string              `json:"model"`
		Messages    []providers.Message `json:"messages"`
		Temperature *float64            `json:"temperature,omitempty"`
		MaxTokens   *int                `json:"max_tokens,omitempty"`
	}{
		ProjectID:   projectID,
		Model:       req.Model,
		Messages:    req.Messages,
		Temperature: req.Temperature,
		MaxTokens:   req.MaxTokens,
	})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(payload)
	return "cache:exact:" + hex.EncodeToString(sum[:]), nil
}

// RedisExactCache stores exact-match responses in Redis.
type RedisExactCache struct {
	client *redis.Client
}

// NewRedisExact creates a Redis-backed exact-match cache.
func NewRedisExact(client *redis.Client) *RedisExactCache {
	return &RedisExactCache{client: client}
}

// Get fetches a cached response by key.
func (c *RedisExactCache) Get(ctx context.Context, key string) (*providers.ChatResponse, bool, error) {
	raw, err := c.client.Get(ctx, key).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("redis cache get: %w", err)
	}
	var resp providers.ChatResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, false, fmt.Errorf("unmarshal cached response: %w", err)
	}
	return &resp, true, nil
}

// Set stores a response in Redis with the given TTL.
func (c *RedisExactCache) Set(ctx context.Context, key string, resp *providers.ChatResponse, ttl time.Duration) error {
	raw, err := json.Marshal(resp)
	if err != nil {
		return fmt.Errorf("marshal cache response: %w", err)
	}
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	if err := c.client.Set(ctx, key, raw, ttl).Err(); err != nil {
		return fmt.Errorf("redis cache set: %w", err)
	}
	return nil
}

type memCacheEntry struct {
	resp      *providers.ChatResponse
	expiresAt time.Time
}

// MemoryExactCache is an in-memory exact-match cache for tests and fallback mode.
type MemoryExactCache struct {
	mu      sync.RWMutex
	entries map[string]memCacheEntry
}

// NewMemoryExact creates an in-memory exact-match cache.
func NewMemoryExact() *MemoryExactCache {
	return &MemoryExactCache{
		entries: make(map[string]memCacheEntry),
	}
}

// Get retrieves a non-expired response from memory.
func (c *MemoryExactCache) Get(_ context.Context, key string) (*providers.ChatResponse, bool, error) {
	c.mu.RLock()
	entry, ok := c.entries[key]
	c.mu.RUnlock()
	if !ok || time.Now().After(entry.expiresAt) {
		return nil, false, nil
	}
	return entry.resp, true, nil
}

// Set stores a response in memory with the given TTL.
func (c *MemoryExactCache) Set(_ context.Context, key string, resp *providers.ChatResponse, ttl time.Duration) error {
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	c.mu.Lock()
	c.entries[key] = memCacheEntry{resp: resp, expiresAt: time.Now().Add(ttl)}
	c.mu.Unlock()
	return nil
}
