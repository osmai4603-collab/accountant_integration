package reliability

import (
	"sync"
	"testing"
	"time"
)

func TestRetryPolicyFullJitterAndCaps(t *testing.T) {
	policy := RetryPolicy{BaseDelay: 100 * time.Millisecond, MaxDelay: 250 * time.Millisecond, MaxAttempts: 4, RandomInt63n: func(n int64) int64 { return n - 1 }}
	for attempt, want := range map[int]time.Duration{
		1: 100 * time.Millisecond,
		2: 200 * time.Millisecond,
		3: 250 * time.Millisecond,
		4: 250 * time.Millisecond,
	} {
		got, err := policy.Delay(attempt)
		if err != nil || got != want {
			t.Fatalf("Delay(%d) = %s, %v; want %s", attempt, got, err, want)
		}
	}
	policy.RandomInt63n = func(int64) int64 { return 0 }
	if got, err := policy.Delay(2); err != nil || got != 0 {
		t.Fatalf("Full Jitter lower bound = %s, %v; want 0", got, err)
	}
}

func TestRetryBudgetLimitsRetriesPerWindow(t *testing.T) {
	budget, err := NewRetryBudget(2, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	if !budget.TryAcquire(now) || !budget.TryAcquire(now.Add(time.Second)) || budget.TryAcquire(now.Add(2*time.Second)) {
		t.Fatal("budget did not enforce its limit")
	}
	if !budget.TryAcquire(now.Add(time.Minute)) {
		t.Fatal("budget did not reset after its window")
	}
}

func TestRetryBudgetIsConcurrencySafe(t *testing.T) {
	budget, _ := NewRetryBudget(10, time.Minute)
	now := time.Now()
	var wg sync.WaitGroup
	var mu sync.Mutex
	accepted := 0
	for range 100 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if budget.TryAcquire(now) {
				mu.Lock()
				accepted++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if accepted != 10 {
		t.Fatalf("accepted retries = %d, want 10", accepted)
	}
}

func TestCircuitBreakerOpensAndAllowsSingleHalfOpenProbe(t *testing.T) {
	breaker, _ := NewCircuitBreaker(2, time.Second)
	now := time.Now()
	breaker.now = func() time.Time { return now }
	breaker.RecordFailure()
	if !breaker.Allow() {
		t.Fatal("breaker opened before threshold")
	}
	breaker.RecordFailure()
	if breaker.Allow() {
		t.Fatal("breaker allowed request while open")
	}
	now = now.Add(time.Second)
	if !breaker.Allow() || breaker.Allow() {
		t.Fatal("breaker did not permit exactly one half-open probe")
	}
	breaker.RecordSuccess()
	if !breaker.Allow() {
		t.Fatal("successful probe did not close the breaker")
	}
}
