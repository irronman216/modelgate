package ratelimit

import (
	"context"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// Result describes the outcome of a rate-limit check.
type Result struct {
	Allowed           bool
	Remaining         int
	Limit             int
	RetryAfterSeconds int
}

// Limiter enforces per-key request-per-minute limits.
type Limiter interface {
	Allow(ctx context.Context, keyID string, rpm int) (Result, error)
	CurrentUsage(ctx context.Context, keyID string, rpm int) (int, error)
}

var tokenBucketScript = redis.NewScript(`
local key = KEYS[1]
local capacity = tonumber(ARGV[1])
local refill_per_ms = tonumber(ARGV[2])
local now_ms = tonumber(ARGV[3])

local data = redis.call("HMGET", key, "tokens", "last_ms")
local tokens = tonumber(data[1])
local last_ms = tonumber(data[2])

if tokens == nil then
	tokens = capacity
	last_ms = now_ms
else
	local elapsed = math.max(0, now_ms - last_ms)
	tokens = math.min(capacity, tokens + elapsed * refill_per_ms)
	last_ms = now_ms
end

local allowed = 0
local retry_after = 0
if tokens >= 1 then
	tokens = tokens - 1
	allowed = 1
else
	local needed = 1 - tokens
	if refill_per_ms > 0 then
		retry_after = math.ceil((needed / refill_per_ms) / 1000)
	else
		retry_after = 60
	end
end

redis.call("HMSET", key, "tokens", tokens, "last_ms", last_ms)
redis.call("EXPIRE", key, 120)

return {allowed, math.floor(tokens), retry_after}
`)

// RedisLimiter implements an atomic token-bucket rate limiter in Redis.
type RedisLimiter struct {
	client *redis.Client
	now    func() time.Time
}

// NewRedis creates a Redis-backed token-bucket rate limiter.
func NewRedis(client *redis.Client) *RedisLimiter {
	return &RedisLimiter{
		client: client,
		now:    time.Now,
	}
}

// Allow consumes 1 token from the key's bucket if available.
func (l *RedisLimiter) Allow(ctx context.Context, keyID string, rpm int) (Result, error) {
	if rpm <= 0 {
		return Result{Allowed: true, Limit: 0}, nil
	}
	redisKey := fmt.Sprintf("rl:%s", keyID)
	refillPerMs := float64(rpm) / 60000.0
	nowMs := l.now().UnixMilli()

	vals, err := tokenBucketScript.Run(ctx, l.client, []string{redisKey}, rpm, refillPerMs, nowMs).Int64Slice()
	if err != nil {
		return Result{}, fmt.Errorf("run rate limit script: %w", err)
	}
	if len(vals) < 3 {
		return Result{}, fmt.Errorf("unexpected rate limit script result length: %d", len(vals))
	}

	return Result{
		Allowed:           vals[0] == 1,
		Remaining:         int(vals[1]),
		Limit:             rpm,
		RetryAfterSeconds: int(vals[2]),
	}, nil
}

// CurrentUsage estimates how many requests have been consumed from the current bucket.
func (l *RedisLimiter) CurrentUsage(ctx context.Context, keyID string, rpm int) (int, error) {
	if rpm <= 0 {
		return 0, nil
	}
	redisKey := fmt.Sprintf("rl:%s", keyID)
	vals, err := l.client.HMGet(ctx, redisKey, "tokens", "last_ms").Result()
	if err != nil {
		return 0, fmt.Errorf("read rate limit bucket: %w", err)
	}
	if vals[0] == nil || vals[1] == nil {
		return 0, nil
	}
	var tokens float64
	var lastMs int64
	_, _ = fmt.Sscanf(fmt.Sprint(vals[0]), "%f", &tokens)
	_, _ = fmt.Sscanf(fmt.Sprint(vals[1]), "%d", &lastMs)

	elapsed := math.Max(0, float64(l.now().UnixMilli()-lastMs))
	refilled := math.Min(float64(rpm), tokens+elapsed*(float64(rpm)/60000.0))
	used := int(math.Round(float64(rpm) - refilled))
	if used < 0 {
		used = 0
	}
	return used, nil
}

type memBucket struct {
	tokens float64
	last   time.Time
}

// MemoryLimiter is an in-memory token-bucket rate limiter for tests and single-node fallback.
type MemoryLimiter struct {
	mu      sync.Mutex
	buckets map[string]*memBucket
	now     func() time.Time
}

// NewMemory creates an in-memory token-bucket rate limiter.
func NewMemory() *MemoryLimiter {
	return &MemoryLimiter{
		buckets: make(map[string]*memBucket),
		now:     time.Now,
	}
}

// Allow consumes 1 token from the in-memory bucket if available.
func (l *MemoryLimiter) Allow(_ context.Context, keyID string, rpm int) (Result, error) {
	if rpm <= 0 {
		return Result{Allowed: true, Limit: 0}, nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	b, ok := l.buckets[keyID]
	if !ok {
		b = &memBucket{tokens: float64(rpm), last: now}
		l.buckets[keyID] = b
	} else {
		elapsed := now.Sub(b.last).Seconds()
		b.tokens = math.Min(float64(rpm), b.tokens+elapsed*(float64(rpm)/60.0))
		b.last = now
	}

	if b.tokens >= 1 {
		b.tokens -= 1
		return Result{
			Allowed:   true,
			Remaining: int(math.Floor(b.tokens)),
			Limit:     rpm,
		}, nil
	}

	retry := int(math.Ceil((1.0 - b.tokens) / (float64(rpm) / 60.0)))
	if retry < 1 {
		retry = 1
	}
	return Result{
		Allowed:           false,
		Remaining:         0,
		Limit:             rpm,
		RetryAfterSeconds: retry,
	}, nil
}

// CurrentUsage returns the approximate number of tokens consumed from the bucket.
func (l *MemoryLimiter) CurrentUsage(_ context.Context, keyID string, rpm int) (int, error) {
	if rpm <= 0 {
		return 0, nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	b, ok := l.buckets[keyID]
	if !ok {
		return 0, nil
	}
	elapsed := l.now().Sub(b.last).Seconds()
	refilled := math.Min(float64(rpm), b.tokens+elapsed*(float64(rpm)/60.0))
	used := int(math.Round(float64(rpm) - refilled))
	if used < 0 {
		used = 0
	}
	return used, nil
}
