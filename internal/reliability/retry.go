package reliability

import (
	"errors"
	"math/rand"
	"sync"
	"time"
)

// RetryPolicy bounds retries and applies exponential Full Jitter.
type RetryPolicy struct {
	BaseDelay    time.Duration
	MaxDelay     time.Duration
	MaxAttempts  int
	RandomInt63n func(int64) int64
}

func DefaultRetryPolicy() RetryPolicy {
	return RetryPolicy{
		BaseDelay:    time.Second,
		MaxDelay:     5 * time.Minute,
		MaxAttempts:  5,
		RandomInt63n: rand.Int63n,
	}
}

// Delay returns a random duration in [0, exponentialCap] for a 1-based
// processing attempt. The cap is min(MaxDelay, BaseDelay*2^(attempt-1)).
func (p RetryPolicy) Delay(attempt int) (time.Duration, error) {
	if p.BaseDelay <= 0 || p.MaxDelay <= 0 || p.MaxAttempts <= 0 || attempt < 1 {
		return 0, errors.New("reliability: positive delays, max attempts, and attempt number are required")
	}
	capDelay := p.BaseDelay
	for n := 1; n < attempt && capDelay < p.MaxDelay; n++ {
		if capDelay > p.MaxDelay/2 {
			capDelay = p.MaxDelay
			break
		}
		capDelay *= 2
	}
	if capDelay > p.MaxDelay {
		capDelay = p.MaxDelay
	}
	random := p.RandomInt63n
	if random == nil {
		random = rand.Int63n
	}
	span := int64(capDelay)
	if span < 1 {
		return 0, nil
	}
	return time.Duration(random(span + 1)), nil
}

func (p RetryPolicy) NextRetryAt(attempt int, now time.Time) (time.Time, error) {
	delay, err := p.Delay(attempt)
	if err != nil {
		return time.Time{}, err
	}
	return now.Add(delay), nil
}

// RetryBudget limits the number of retries allowed in a rolling fixed window.
// It is safe to share between worker goroutines within one process.
type RetryBudget struct {
	mu       sync.Mutex
	limit    int
	window   time.Duration
	used     int
	windowAt time.Time
}

// Snapshot reports the current process-local retry usage and configured limit.
func (b *RetryBudget) Snapshot(now time.Time) (used, limit int) {
	if b == nil {
		return 0, 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.windowAt.IsZero() || !now.Before(b.windowAt.Add(b.window)) {
		b.windowAt = now
		b.used = 0
	}
	return b.used, b.limit
}

func NewRetryBudget(limit int, window time.Duration) (*RetryBudget, error) {
	if limit <= 0 || window <= 0 {
		return nil, errors.New("reliability: retry budget requires a positive limit and window")
	}
	return &RetryBudget{limit: limit, window: window}, nil
}

func (b *RetryBudget) TryAcquire(now time.Time) bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.windowAt.IsZero() || !now.Before(b.windowAt.Add(b.window)) {
		b.windowAt = now
		b.used = 0
	}
	if b.used >= b.limit {
		return false
	}
	b.used++
	return true
}

// CircuitBreaker is a small concurrency-safe breaker for engine submissions.
type CircuitBreaker struct {
	mu               sync.Mutex
	threshold        int
	cooldown         time.Duration
	failures         int
	openUntil        time.Time
	halfOpenInFlight bool
	now              func() time.Time
}

type CircuitState string

const (
	CircuitClosed   CircuitState = "closed"
	CircuitOpen     CircuitState = "open"
	CircuitHalfOpen CircuitState = "half_open"
)

func NewCircuitBreaker(threshold int, cooldown time.Duration) (*CircuitBreaker, error) {
	if threshold <= 0 || cooldown <= 0 {
		return nil, errors.New("reliability: circuit breaker requires a positive threshold and cooldown")
	}
	return &CircuitBreaker{threshold: threshold, cooldown: cooldown, now: time.Now}, nil
}

func (b *CircuitBreaker) Allow() bool {
	if b == nil {
		return true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.openUntil.IsZero() {
		return true
	}
	now := b.clock()
	if now.Before(b.openUntil) {
		return false
	}
	if b.halfOpenInFlight {
		return false
	}
	b.halfOpenInFlight = true
	return true
}

// State returns the current process-local breaker state.
func (b *CircuitBreaker) State() CircuitState {
	if b == nil {
		return CircuitClosed
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.openUntil.IsZero() {
		return CircuitClosed
	}
	if b.clock().Before(b.openUntil) {
		return CircuitOpen
	}
	return CircuitHalfOpen
}

func (b *CircuitBreaker) RecordSuccess() {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.failures = 0
	b.openUntil = time.Time{}
	b.halfOpenInFlight = false
	b.mu.Unlock()
}

func (b *CircuitBreaker) RecordFailure() {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.failures++
	b.halfOpenInFlight = false
	if b.failures >= b.threshold {
		b.openUntil = b.clock().Add(b.cooldown)
	}
}

// ReleaseProbe returns a half-open probe slot without classifying an unknown
// outcome as a definitive failure or success.
func (b *CircuitBreaker) ReleaseProbe() {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.halfOpenInFlight = false
	b.mu.Unlock()
}

func (b *CircuitBreaker) clock() time.Time {
	if b.now == nil {
		return time.Now()
	}
	return b.now()
}
