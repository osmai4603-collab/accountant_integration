package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestRateLimiterReturns429AndRetryAfter(t *testing.T) {
	limiter := NewRateLimiter(1, 1)
	defer limiter.Close()
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := limiter.Middleware(next)

	request := httptest.NewRequest(http.MethodGet, "/v1/inbound/pos/events", nil)
	request.RemoteAddr = "192.0.2.10:1234"
	first := httptest.NewRecorder()
	handler.ServeHTTP(first, request)
	if first.Code != http.StatusOK {
		t.Fatalf("first status=%d", first.Code)
	}

	second := httptest.NewRecorder()
	handler.ServeHTTP(second, request)
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("second status=%d body=%s", second.Code, second.Body.String())
	}
	if second.Header().Get("Retry-After") == "" {
		t.Fatal("429 response missing Retry-After")
	}
}

func TestRateLimiterExemptsHealthProbes(t *testing.T) {
	limiter := NewRateLimiter(0.001, 1)
	defer limiter.Close()
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := limiter.Middleware(next)

	for _, path := range []string{"/livez", "/readyz", "/startupz", "/v1/health/live", "/admin/v1/health/ready"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.RemoteAddr = "192.0.2.20:1234"
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Errorf("health path %s status=%d", path, response.Code)
		}
	}
}

func TestRateLimiterSeparatesRemoteClients(t *testing.T) {
	limiter := NewRateLimiter(1, 1)
	defer limiter.Close()
	handler := limiter.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for _, remote := range []string{"192.0.2.30:1234", "192.0.2.31:1234"} {
		request := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
		request.RemoteAddr = remote
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("remote %s status=%d", remote, response.Code)
		}
	}
}

func TestRateLimiterIgnoresSpoofedHeadersFromUntrustedRemoteAddr(t *testing.T) {
	limiter := NewRateLimiterWithTrustedProxies(0.001, 1, []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"),
	})
	defer limiter.Close()
	handler := limiter.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	first := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
	first.RemoteAddr = "198.51.100.10:1234"
	first.Header.Set("X-Forwarded-For", "203.0.113.1")
	first.Header.Set("X-Real-IP", "203.0.113.1")
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, first)
	if rec1.Code != http.StatusOK {
		t.Fatalf("first status=%d, want 200", rec1.Code)
	}

	// Same untrusted RemoteAddr with different spoofed headers must share the same bucket and be rate-limited.
	second := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
	second.RemoteAddr = "198.51.100.10:5678"
	second.Header.Set("X-Forwarded-For", "203.0.113.2")
	second.Header.Set("X-Real-IP", "203.0.113.3")
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, second)
	if rec2.Code != http.StatusTooManyRequests {
		t.Fatalf("second status=%d, want 429 (spoofed headers should be ignored)", rec2.Code)
	}
}

func TestRateLimiterHonorsXForwardedForFromTrustedProxy(t *testing.T) {
	limiter := NewRateLimiterWithTrustedProxies(0.001, 1, []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("127.0.0.1/32"),
	})
	defer limiter.Close()
	handler := limiter.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Two distinct clients behind a trusted proxy chain get separate rate-limit buckets.
	req1 := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
	req1.RemoteAddr = "10.0.0.5:443"
	req1.Header.Set("X-Forwarded-For", "198.51.100.99, 203.0.113.10, 10.0.0.2")
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("client 1 status=%d, want 200", rec1.Code)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
	req2.RemoteAddr = "10.0.0.5:443"
	req2.Header.Set("X-Forwarded-For", "198.51.100.99, 203.0.113.11, 10.0.0.2")
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("client 2 status=%d, want 200", rec2.Code)
	}

	// Same rightmost untrusted client IP (203.0.113.10) even with a different spoofed leftmost IP is rate-limited.
	req3 := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
	req3.RemoteAddr = "10.0.0.6:443"
	req3.Header.Set("X-Forwarded-For", "198.51.100.77, 203.0.113.10")
	rec3 := httptest.NewRecorder()
	handler.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusTooManyRequests {
		t.Fatalf("client 1 repeat status=%d, want 429", rec3.Code)
	}
}

func TestRateLimiterHonorsXRealIPFromTrustedProxy(t *testing.T) {
	limiter := NewRateLimiterWithTrustedProxies(0.001, 1, []netip.Prefix{
		netip.MustParsePrefix("127.0.0.1/32"),
	})
	defer limiter.Close()
	handler := limiter.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req1 := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
	req1.RemoteAddr = "127.0.0.1:8080"
	req1.Header.Set("X-Real-IP", "203.0.113.20")
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("first status=%d, want 200", rec1.Code)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
	req2.RemoteAddr = "127.0.0.1:8081"
	req2.Header.Set("X-Real-IP", "203.0.113.21")
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("second client status=%d, want 200", rec2.Code)
	}

	req3 := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
	req3.RemoteAddr = "127.0.0.1:8082"
	req3.Header.Set("X-Real-IP", "203.0.113.20")
	rec3 := httptest.NewRecorder()
	handler.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusTooManyRequests {
		t.Fatalf("repeat client status=%d, want 429", rec3.Code)
	}
}

func TestRateLimiterBoundsBucketMap(t *testing.T) {
	limiter := NewRateLimiter(1, 1)
	defer limiter.Close()
	limiter.maxBuckets = 32

	base := time.Now()
	for i := 0; i < 1000; i++ {
		key := fmt.Sprintf("192.0.2.%d|token-%d|connector", i/256, i)
		limiter.allow(key, base.Add(time.Duration(i)*time.Millisecond))
	}

	limiter.mu.Lock()
	got := len(limiter.buckets)
	limiter.mu.Unlock()
	if got > limiter.maxBuckets {
		t.Fatalf("bucket count=%d, want <= %d", got, limiter.maxBuckets)
	}
	if got != limiter.maxBuckets {
		t.Fatalf("bucket count=%d, want %d", got, limiter.maxBuckets)
	}
}
