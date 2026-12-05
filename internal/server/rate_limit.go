package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type bucket struct {
	tokens     float64
	lastRefill time.Time
	lastSeen   time.Time
}

// RateLimiter applies a per-client token bucket to HTTP requests.
type RateLimiter struct {
	rps       float64
	burst     float64
	mu        sync.Mutex
	buckets   map[string]*bucket
	stop      chan struct{}
	closeOnce sync.Once
}

func NewRateLimiter(rps float64, burst int) *RateLimiter {
	if rps <= 0 {
		rps = 20
	}
	if burst <= 0 {
		burst = 40
	}
	l := &RateLimiter{
		rps:     rps,
		burst:   float64(burst),
		buckets: make(map[string]*bucket),
		stop:    make(chan struct{}),
	}
	go l.cleanExpired(time.Minute)
	return l
}

func (l *RateLimiter) Close() {
	l.closeOnce.Do(func() {
		close(l.stop)
	})
}

func (l *RateLimiter) cleanExpired(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case now := <-ticker.C:
			l.mu.Lock()
			for key, b := range l.buckets {
				if now.Sub(b.lastSeen) > 10*time.Minute {
					delete(l.buckets, key)
				}
			}
			l.mu.Unlock()
		case <-l.stop:
			return
		}
	}
}

// Middleware wraps an HTTP handler and excludes health probe endpoints.
func (l *RateLimiter) Middleware(next http.Handler) http.Handler {
	if next == nil {
		next = http.NewServeMux()
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isHealthProbe(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		key := rateLimitKey(r)
		retryAfter, allowed := l.allow(key, time.Now())
		if !allowed {
			w.Header().Set("Retry-After", retryAfter)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "rate limit exceeded"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Handler is an alias kept for callers that prefer handler terminology.
func (l *RateLimiter) Handler(next http.Handler) http.Handler {
	return l.Middleware(next)
}

func (l *RateLimiter) allow(key string, now time.Time) (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{tokens: l.burst, lastRefill: now, lastSeen: now}
		l.buckets[key] = b
	}

	elapsed := now.Sub(b.lastRefill).Seconds()
	if elapsed > 0 {
		b.tokens = math.Min(l.burst, b.tokens+elapsed*l.rps)
		b.lastRefill = now
	}
	b.lastSeen = now

	if b.tokens >= 1 {
		b.tokens--
		return "", true
	}

	seconds := math.Ceil((1 - b.tokens) / l.rps)
	if seconds < 1 {
		seconds = 1
	}
	return formatSeconds(seconds), false
}

func formatSeconds(seconds float64) string {
	return strconv.Itoa(int(math.Ceil(seconds)))
}

func rateLimitKey(r *http.Request) string {
	host := r.RemoteAddr
	if parsedHost, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		host = parsedHost
	}

	identity := strings.TrimSpace(r.Header.Get("Authorization"))
	if identity != "" {
		sum := sha256.Sum256([]byte(identity))
		identity = hex.EncodeToString(sum[:])
	}

	connector := ""
	if strings.HasPrefix(r.URL.Path, "/v1/inbound/") {
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(parts) >= 3 {
			connector = parts[2]
		}
	}

	return strings.Join([]string{host, identity, connector}, "|")
}

func isHealthProbe(path string) bool {
	switch path {
	case "/livez", "/readyz", "/startupz",
		"/v1/health/live", "/v1/health/ready",
		"/admin/v1/health/live", "/admin/v1/health/ready":
		return true
	default:
		return false
	}
}
