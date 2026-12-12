package budget

import (
	"context"
	"testing"
)

func TestMemoryTrackerBudgetEnforcement(t *testing.T) {
	ctx := context.Background()
	tr := NewMemory()

	status, err := tr.CheckBudget(ctx, "key-1", 1.00, 10.00)
	if err != nil || !status.Allowed || status.RemainingTodayUSD != 1.00 {
		t.Fatalf("unexpected initial status: %+v err=%v", status, err)
	}

	if err := tr.RecordSpend(ctx, "key-1", 0.45); err != nil {
		t.Fatalf("record spend failed: %v", err)
	}

	status, err = tr.CheckBudget(ctx, "key-1", 1.00, 10.00)
	if err != nil || !status.Allowed || status.SpentTodayUSD != 0.45 {
		t.Fatalf("unexpected status after 0.45 spend: %+v err=%v", status, err)
	}

	if err := tr.RecordSpend(ctx, "key-1", 0.60); err != nil {
		t.Fatalf("record spend failed: %v", err)
	}

	status, err = tr.CheckBudget(ctx, "key-1", 1.00, 10.00)
	if err != nil || status.Allowed || status.RemainingTodayUSD != 0 {
		t.Fatalf("expected budget exceeded, got %+v err=%v", status, err)
	}
}
