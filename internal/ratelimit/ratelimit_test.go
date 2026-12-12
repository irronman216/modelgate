package ratelimit

import (
	"context"
	"testing"
	"time"
)

func TestMemoryLimiterTokenBucket(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	lim := NewMemory()
	lim.now = func() time.Time { return now }

	ctx := context.Background()

	// Bucket capacity = 2 rpm
	res1, err := lim.Allow(ctx, "key-1", 2)
	if err != nil || !res1.Allowed || res1.Remaining != 1 {
		t.Fatalf("expected 1st request allowed with remaining=1, got %+v err=%v", res1, err)
	}

	res2, err := lim.Allow(ctx, "key-1", 2)
	if err != nil || !res2.Allowed || res2.Remaining != 0 {
		t.Fatalf("expected 2nd request allowed with remaining=0, got %+v err=%v", res2, err)
	}

	// 3rd immediate request should be rejected with RetryAfter > 0
	res3, err := lim.Allow(ctx, "key-1", 2)
	if err != nil || res3.Allowed || res3.RetryAfterSeconds <= 0 {
		t.Fatalf("expected 3rd request rejected with retry_after>0, got %+v err=%v", res3, err)
	}

	// Advance 30 seconds -> 1 token refilled (2/min = 1 per 30s)
	now = now.Add(30 * time.Second)
	res4, err := lim.Allow(ctx, "key-1", 2)
	if err != nil || !res4.Allowed {
		t.Fatalf("expected request after 30s refill to be allowed, got %+v err=%v", res4, err)
	}
}
