package router

import (
	"sync"
	"time"
)

// CircuitState represents the state of a per-provider circuit breaker.
type CircuitState string

const (
	StateClosed   CircuitState = "closed"
	StateOpen     CircuitState = "open"
	StateHalfOpen CircuitState = "half-open"
)

type providerCircuit struct {
	state           CircuitState
	failures        int
	openedAt        time.Time
	halfOpenProbing bool
}

// CircuitBreaker tracks consecutive provider failures and opens the circuit during cooldowns.
type CircuitBreaker struct {
	mu               sync.Mutex
	failureThreshold int
	cooldown         time.Duration
	circuits         map[string]*providerCircuit
	now              func() time.Time
}

// NewCircuitBreaker creates a CircuitBreaker with the given failure threshold and cooldown.
func NewCircuitBreaker(failureThreshold int, cooldown time.Duration) *CircuitBreaker {
	if failureThreshold <= 0 {
		failureThreshold = 3
	}
	if cooldown <= 0 {
		cooldown = 30 * time.Second
	}
	return &CircuitBreaker{
		failureThreshold: failureThreshold,
		cooldown:         cooldown,
		circuits:         make(map[string]*providerCircuit),
		now:              time.Now,
	}
}

// State returns the current CircuitState for a provider.
func (cb *CircuitBreaker) State(provider string) CircuitState {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	c, ok := cb.circuits[provider]
	if !ok {
		return StateClosed
	}
	if c.state == StateOpen && !cb.now().Before(c.openedAt.Add(cb.cooldown)) {
		return StateHalfOpen
	}
	return c.state
}

// Allow reports whether a request should be attempted against the provider.
func (cb *CircuitBreaker) Allow(provider string) bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	c, ok := cb.circuits[provider]
	if !ok {
		return true
	}

	switch c.state {
	case StateClosed:
		return true
	case StateOpen:
		if !cb.now().Before(c.openedAt.Add(cb.cooldown)) {
			c.state = StateHalfOpen
			c.halfOpenProbing = true
			return true
		}
		return false
	case StateHalfOpen:
		if !c.halfOpenProbing {
			c.halfOpenProbing = true
			return true
		}
		return false
	default:
		return true
	}
}

// RecordSuccess resets the provider's failure count and closes the circuit.
func (cb *CircuitBreaker) RecordSuccess(provider string) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.circuits[provider] = &providerCircuit{state: StateClosed}
}

// RecordFailure increments the provider's failure count and opens the circuit if the threshold is reached.
func (cb *CircuitBreaker) RecordFailure(provider string) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	c, ok := cb.circuits[provider]
	if !ok {
		c = &providerCircuit{state: StateClosed}
		cb.circuits[provider] = c
	}

	c.failures++
	c.halfOpenProbing = false
	if c.state == StateHalfOpen || c.failures >= cb.failureThreshold {
		c.state = StateOpen
		c.openedAt = cb.now()
	}
}
