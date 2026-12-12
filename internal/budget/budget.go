package budget

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// Status represents a key's current daily and monthly spend vs. limits.
type Status struct {
	Allowed           bool
	SpentTodayUSD     float64
	DailyBudgetUSD    float64
	RemainingTodayUSD float64
	SpentMonthUSD     float64
	MonthlyBudgetUSD  float64
	ResetsAt          time.Time
}

// Tracker enforces daily/monthly spend caps and records actual request costs.
type Tracker interface {
	CheckBudget(ctx context.Context, keyID string, dailyLimit, monthlyLimit float64) (Status, error)
	RecordSpend(ctx context.Context, keyID string, costUSD float64) error
}

// RedisTracker tracks per-key daily and monthly spend in Redis using atomic INCRBYFLOAT.
type RedisTracker struct {
	client *redis.Client
	now    func() time.Time
}

// NewRedis creates a Redis-backed budget tracker.
func NewRedis(client *redis.Client) *RedisTracker {
	return &RedisTracker{
		client: client,
		now:    func() time.Time { return time.Now().UTC() },
	}
}

func (t *RedisTracker) keysFor(keyID string, now time.Time) (dailyKey, monthlyKey string, resetAt time.Time) {
	dailyKey = fmt.Sprintf("budget:%s:%s", keyID, now.Format("20060102"))
	monthlyKey = fmt.Sprintf("budget:%s:%s", keyID, now.Format("200601"))
	nextDay := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.UTC)
	return dailyKey, monthlyKey, nextDay
}

// CheckBudget reads current daily and monthly spend and checks if the key is within budget.
func (t *RedisTracker) CheckBudget(ctx context.Context, keyID string, dailyLimit, monthlyLimit float64) (Status, error) {
	now := t.now()
	dailyKey, monthlyKey, resetAt := t.keysFor(keyID, now)

	vals, err := t.client.MGet(ctx, dailyKey, monthlyKey).Result()
	if err != nil {
		return Status{}, fmt.Errorf("read budget counters: %w", err)
	}

	spentToday := parseFloat(vals[0])
	spentMonth := parseFloat(vals[1])

	return buildStatus(spentToday, dailyLimit, spentMonth, monthlyLimit, resetAt), nil
}

// RecordSpend atomically adds costUSD to both the daily and monthly Redis counters.
func (t *RedisTracker) RecordSpend(ctx context.Context, keyID string, costUSD float64) error {
	if costUSD <= 0 {
		return nil
	}
	now := t.now()
	dailyKey, monthlyKey, _ := t.keysFor(keyID, now)

	pipe := t.client.Pipeline()
	pipe.IncrByFloat(ctx, dailyKey, costUSD)
	pipe.Expire(ctx, dailyKey, 26*time.Hour)
	pipe.IncrByFloat(ctx, monthlyKey, costUSD)
	pipe.Expire(ctx, monthlyKey, 32*24*time.Hour)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("record budget spend: %w", err)
	}
	return nil
}

// MemoryTracker is an in-memory budget tracker for tests and single-node fallback.
type MemoryTracker struct {
	mu      sync.Mutex
	daily   map[string]float64
	monthly map[string]float64
	now     func() time.Time
}

// NewMemory creates an in-memory budget tracker.
func NewMemory() *MemoryTracker {
	return &MemoryTracker{
		daily:   make(map[string]float64),
		monthly: make(map[string]float64),
		now:     func() time.Time { return time.Now().UTC() },
	}
}

// CheckBudget returns the current spend status from memory.
func (t *MemoryTracker) CheckBudget(_ context.Context, keyID string, dailyLimit, monthlyLimit float64) (Status, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := t.now()
	dailyKey := fmt.Sprintf("%s:%s", keyID, now.Format("20060102"))
	monthlyKey := fmt.Sprintf("%s:%s", keyID, now.Format("200601"))
	resetAt := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.UTC)

	return buildStatus(t.daily[dailyKey], dailyLimit, t.monthly[monthlyKey], monthlyLimit, resetAt), nil
}

// RecordSpend adds costUSD to the in-memory daily and monthly counters.
func (t *MemoryTracker) RecordSpend(_ context.Context, keyID string, costUSD float64) error {
	if costUSD <= 0 {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	now := t.now()
	dailyKey := fmt.Sprintf("%s:%s", keyID, now.Format("20060102"))
	monthlyKey := fmt.Sprintf("%s:%s", keyID, now.Format("200601"))

	t.daily[dailyKey] += costUSD
	t.monthly[monthlyKey] += costUSD
	return nil
}

func buildStatus(spentToday, dailyLimit, spentMonth, monthlyLimit float64, resetAt time.Time) Status {
	allowed := true
	if dailyLimit > 0 && spentToday >= dailyLimit {
		allowed = false
	}
	if monthlyLimit > 0 && spentMonth >= monthlyLimit {
		allowed = false
	}

	remainingToday := 0.0
	if dailyLimit > 0 {
		remainingToday = dailyLimit - spentToday
		if remainingToday < 0 {
			remainingToday = 0
		}
	}

	return Status{
		Allowed:           allowed,
		SpentTodayUSD:     spentToday,
		DailyBudgetUSD:    dailyLimit,
		RemainingTodayUSD: remainingToday,
		SpentMonthUSD:     spentMonth,
		MonthlyBudgetUSD:  monthlyLimit,
		ResetsAt:          resetAt,
	}
}

func parseFloat(val any) float64 {
	if val == nil {
		return 0
	}
	f, err := strconv.ParseFloat(fmt.Sprint(val), 64)
	if err != nil {
		return 0
	}
	return f
}
