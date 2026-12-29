package pricing

import (
	"context"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ModelPrice holds per-1k token prices in USD for a model.
type ModelPrice struct {
	InputPer1K  float64
	OutputPer1K float64
}

// Calculator computes request costs from token counts and model pricing.
type Calculator struct {
	mu     sync.RWMutex
	prices map[string]ModelPrice
}

// NewCalculator creates a Calculator preloaded with default model prices.
func NewCalculator() *Calculator {
	return &Calculator{
		prices: map[string]ModelPrice{
			"gpt-4o":                {InputPer1K: 0.0025, OutputPer1K: 0.0100},
			"gpt-4o-mini":           {InputPer1K: 0.00015, OutputPer1K: 0.0006},
			"gemini-3.5-flash-lite": {InputPer1K: 0.00010, OutputPer1K: 0.0004},
			"gemini-2.5-flash":      {InputPer1K: 0.00015, OutputPer1K: 0.0006},
			"gemini-2.5-pro":        {InputPer1K: 0.00125, OutputPer1K: 0.0100},
			"llama3.2":              {InputPer1K: 0.0, OutputPer1K: 0.0},
		},
	}
}

// LoadFromPostgres refreshes model prices from the models table.
func (c *Calculator) LoadFromPostgres(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx, `
		SELECT model_name, input_price_per_1k, output_price_per_1k
		FROM models
		WHERE active = TRUE
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	updated := make(map[string]ModelPrice)
	for rows.Next() {
		var name string
		var p ModelPrice
		if err := rows.Scan(&name, &p.InputPer1K, &p.OutputPer1K); err != nil {
			return err
		}
		updated[strings.ToLower(strings.TrimSpace(name))] = p
	}
	if err := rows.Err(); err != nil {
		return err
	}

	c.mu.Lock()
	for k, v := range updated {
		c.prices[k] = v
	}
	c.mu.Unlock()
	return nil
}

// Calculate returns the USD cost for prompt and completion tokens on the given model.
func (c *Calculator) Calculate(model string, promptTokens, completionTokens int) float64 {
	c.mu.RLock()
	p, ok := c.prices[strings.ToLower(strings.TrimSpace(model))]
	c.mu.RUnlock()
	if !ok {
		return 0
	}
	inCost := (float64(promptTokens) / 1000.0) * p.InputPer1K
	outCost := (float64(completionTokens) / 1000.0) * p.OutputPer1K
	return inCost + outCost
}
