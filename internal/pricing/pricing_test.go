package pricing

import (
	"math"
	"testing"
)

func TestCalculateCost(t *testing.T) {
	calc := NewCalculator()

	// gpt-4o-mini: $0.00015 / 1k input, $0.0006 / 1k output
	// 1000 input + 500 output = $0.00015 + $0.0003 = $0.00045
	got := calc.Calculate("gpt-4o-mini", 1000, 500)
	want := 0.00045
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("expected %.8f, got %.8f", want, got)
	}

	// Local ollama model is free
	if free := calc.Calculate("llama3.2", 5000, 2000); free != 0 {
		t.Fatalf("expected 0 cost for llama3.2, got %v", free)
	}
}
