package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"net"
	"net/http"
	"net/netip"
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
	rps            float64
	burst          float64
	trustedProxies []netip.Prefix
	mu             sync.Mutex
	buckets        map[string]*bucket
	maxBuckets     int
	stop           chan struct{}
	closeOnce      sync.Once
}

const defaultMaxBuckets = 10_000

func NewRateLimiter(rps float64, burst int) *RateLimiter {
	return NewRateLimiterWithTrustedProxies(rps, burst, nil)
}

// NewRateLimiterWithTrustedProxies creates a RateLimiter that honors
// X-Forwarded-For and X-Real-IP only when r.RemoteAddr is within trustedProxies.
func NewRateLimiterWithTrustedProxies(rps float64, burst int, trustedProxies []netip.Prefix) *RateLimiter {
	if rps <= 0 {
		rps = 20
	}
	if burst <= 0 {
		burst = 40
	}
	l := &RateLimiter{
		rps:            rps,
		burst:          float64(burst),
		trustedProxies: normalizePrefixes(trustedProxies),
		buckets:        make(map[string]*bucket),
		maxBuckets:     defaultMaxBuckets,
		stop:           make(chan struct{}),
	}
	go l.cleanExpired(time.Minute)
	return l
}

func normalizePrefixes(prefixes []netip.Prefix) []netip.Prefix {
	if len(prefixes) == 0 {
		return nil
	}
	out := make([]netip.Prefix, 0, len(prefixes))
	for _, p := range prefixes {
		if p.IsValid() {
			out = append(out, p.Masked())
		}
	}
	return out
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
		key := l.rateLimitKey(r)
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
		if len(l.buckets) >= l.maxBuckets {
			var oldestKey string
			var oldestSeen time.Time
			for existingKey, existing := range l.buckets {
				if oldestKey == "" || existing.lastSeen.Before(oldestSeen) {
					oldestKey = existingKey
					oldestSeen = existing.lastSeen
				}
			}
			if oldestKey != "" {
				delete(l.buckets, oldestKey)
			}
		}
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

func (l *RateLimiter) rateLimitKey(r *http.Request) string {
	host := clientIP(r, l.trustedProxies)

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

func clientIP(r *http.Request, trustedProxies []netip.Prefix) string {
	rawHost := strings.TrimSpace(r.RemoteAddr)
	if parsedHost, _, err := net.SplitHostPort(rawHost); err == nil {
		rawHost = parsedHost
	}
	remoteAddr, err := netip.ParseAddr(rawHost)
	if err != nil {
		return rawHost
	}
	remoteAddr = remoteAddr.Unmap()
	if !isTrustedProxy(remoteAddr, trustedProxies) {
		return remoteAddr.String()
	}

	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		if ip, ok := extractClientFromXFF(xff, trustedProxies); ok {
			return ip.String()
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		if addr, err := netip.ParseAddr(xri); err == nil {
			return addr.Unmap().String()
		}
	}
	return remoteAddr.String()
}

func extractClientFromXFF(xff string, trustedProxies []netip.Prefix) (netip.Addr, bool) {
	parts := strings.Split(xff, ",")
	var lastValid netip.Addr
	var hasValid bool
	for i := len(parts) - 1; i >= 0; i-- {
		part := strings.TrimSpace(parts[i])
		if part == "" {
			continue
		}
		addr, err := netip.ParseAddr(part)
		if err != nil {
			break
		}
		addr = addr.Unmap()
		lastValid = addr
		hasValid = true
		if !isTrustedProxy(addr, trustedProxies) {
			return addr, true
		}
	}
	return lastValid, hasValid
}

func isTrustedProxy(addr netip.Addr, trustedProxies []netip.Prefix) bool {
	if !addr.IsValid() || len(trustedProxies) == 0 {
		return false
	}
	for _, prefix := range trustedProxies {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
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
