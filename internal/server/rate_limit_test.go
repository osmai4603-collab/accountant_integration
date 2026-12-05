package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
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
