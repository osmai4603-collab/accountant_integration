package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds runtime configuration for both API and Worker processes.
type Config struct {
	AppEnv               string
	ServiceName          string
	HTTPAddr             string
	IntegrationDSN       string
	EngineDSN            string
	EngineStatusBaseURL  string
	EngineStatusToken    string
	AdminTokenHMACSecret string
	OutboxHMACSecret     string
	OutboxRequireHTTPS   bool
	OutboxAllowedHosts   []string
	ShutdownGrace        time.Duration

	// HTTP server network timeouts. They protect against slowloris and
	// resource exhaustion; zero values would disable the corresponding limit.
	HTTPReadTimeout       time.Duration
	HTTPReadHeaderTimeout time.Duration
	HTTPWriteTimeout      time.Duration
	HTTPIdleTimeout       time.Duration
	HTTPRateLimitRPS      float64
	HTTPRateLimitBurst    int
	HTTPTrustedProxyCIDRs []netip.Prefix

	// DrainDelay is the pause between marking the process as not-ready and
	// calling http.Server.Shutdown, giving load balancers time to stop routing.
	DrainDelay time.Duration

	// WorkerHealthAddr enables the optional worker health server. Empty means
	// disabled, which avoids colliding with cmd/api's HTTP_ADDR locally.
	WorkerHealthAddr string
	WorkerActorID    string

	WorkerPollWait              time.Duration
	WorkerBatch                 int
	WorkerConcurrency           int
	RetryBudgetLimit            int
	RetryBudgetWindow           time.Duration
	CircuitBreakerThreshold     int
	CircuitBreakerCooldown      time.Duration
	ConnectorPullInterval       time.Duration
	ConnectorTokenEncryptionKey []byte
	UFISEventTypes              []string
	LogLevel                    string
}

// Load reads configuration from environment variables with safe development defaults.
func Load(serviceName string) (Config, error) {
	appEnv := envOrDefault("APP_ENV", "local")

	// Local development and tests should not pay the production drain delay.
	drainDefault := 5 * time.Second
	if appEnv == "local" || appEnv == "test" {
		drainDefault = 0
	}
	cfg := Config{
		AppEnv:                  appEnv,
		ServiceName:             serviceName,
		HTTPAddr:                envOrDefault("HTTP_ADDR", ":8080"),
		IntegrationDSN:          os.Getenv("INTEGRATION_DB_DSN"),
		EngineDSN:               os.Getenv("ENGINE_DB_DSN"),
		EngineStatusBaseURL:     strings.TrimSpace(os.Getenv("ENGINE_STATUS_BASE_URL")),
		EngineStatusToken:       strings.TrimSpace(os.Getenv("ENGINE_STATUS_AUTH_TOKEN")),
		AdminTokenHMACSecret:    os.Getenv("ADMIN_TOKEN_HMAC_SECRET"),
		OutboxHMACSecret:        os.Getenv("OUTBOX_HMAC_SECRET"),
		OutboxRequireHTTPS:      appEnv != "local" && appEnv != "development" && appEnv != "test",
		OutboxAllowedHosts:      csvOrEmpty("OUTBOX_ALLOWED_HOSTS"),
		ShutdownGrace:           15 * time.Second,
		HTTPReadTimeout:         5 * time.Second,
		HTTPReadHeaderTimeout:   2 * time.Second,
		HTTPWriteTimeout:        10 * time.Second,
		HTTPIdleTimeout:         120 * time.Second,
		HTTPRateLimitRPS:        floatOrDefault("HTTP_RATE_LIMIT_RPS", 20),
		HTTPRateLimitBurst:      intOrDefault("HTTP_RATE_LIMIT_BURST", 40),
		DrainDelay:              drainDefault,
		WorkerHealthAddr:        strings.TrimSpace(os.Getenv("WORKER_HEALTH_ADDR")),
		WorkerActorID:           strings.TrimSpace(os.Getenv("WORKER_ACTOR_ID")),
		WorkerPollWait:          2 * time.Second,
		WorkerBatch:             intOrDefault("WORKER_BATCH_SIZE", 50),
		WorkerConcurrency:       1,
		RetryBudgetLimit:        100,
		RetryBudgetWindow:       time.Minute,
		CircuitBreakerThreshold: 5,
		CircuitBreakerCooldown:  30 * time.Second,
		UFISEventTypes:          csvOrEmpty("UFIS_EVENT_TYPES"),
		LogLevel:                envOrDefault("LOG_LEVEL", "info"),
	}
	var err error
	durationFields := []struct {
		key      string
		fallback *time.Duration
	}{
		{"SHUTDOWN_GRACE_PERIOD", &cfg.ShutdownGrace},
		{"HTTP_READ_TIMEOUT", &cfg.HTTPReadTimeout},
		{"HTTP_READ_HEADER_TIMEOUT", &cfg.HTTPReadHeaderTimeout},
		{"HTTP_WRITE_TIMEOUT", &cfg.HTTPWriteTimeout},
		{"HTTP_IDLE_TIMEOUT", &cfg.HTTPIdleTimeout},
		{"DRAIN_DELAY", &cfg.DrainDelay},
		{"WORKER_POLL_INTERVAL", &cfg.WorkerPollWait},
	}
	for _, field := range durationFields {
		*field.fallback, err = strictDurationOrDefault(field.key, *field.fallback)
		if err != nil {
			return Config{}, err
		}
	}
	if cfg.HTTPRateLimitRPS, err = strictFloatOrDefault("HTTP_RATE_LIMIT_RPS", cfg.HTTPRateLimitRPS); err != nil {
		return Config{}, err
	}
	if cfg.HTTPRateLimitBurst, err = strictIntOrDefault("HTTP_RATE_LIMIT_BURST", cfg.HTTPRateLimitBurst); err != nil {
		return Config{}, err
	}
	if cfg.WorkerConcurrency, err = strictIntOrDefault("WORKER_CONCURRENCY", cfg.WorkerConcurrency); err != nil {
		return Config{}, err
	}
	if cfg.HTTPTrustedProxyCIDRs, err = parseTrustedProxyCIDRs("HTTP_TRUSTED_PROXY_CIDRS"); err != nil {
		return Config{}, err
	}
	if cfg.RetryBudgetLimit, err = strictIntOrDefault("RETRY_BUDGET_LIMIT", cfg.RetryBudgetLimit); err != nil {
		return Config{}, err
	}
	if cfg.RetryBudgetWindow, err = strictDurationOrDefault("RETRY_BUDGET_WINDOW", cfg.RetryBudgetWindow); err != nil {
		return Config{}, err
	}
	if cfg.CircuitBreakerThreshold, err = strictIntOrDefault("CIRCUIT_BREAKER_THRESHOLD", cfg.CircuitBreakerThreshold); err != nil {
		return Config{}, err
	}
	if cfg.CircuitBreakerCooldown, err = strictDurationOrDefault("CIRCUIT_BREAKER_COOLDOWN", cfg.CircuitBreakerCooldown); err != nil {
		return Config{}, err
	}
	if rawInterval := strings.TrimSpace(os.Getenv("CONNECTOR_PULL_INTERVAL")); rawInterval != "" {
		cfg.ConnectorPullInterval, err = time.ParseDuration(rawInterval)
		if err != nil {
			return Config{}, fmt.Errorf("config: invalid CONNECTOR_PULL_INTERVAL: %w", err)
		}
	}
	if encodedKey := strings.TrimSpace(os.Getenv("CONNECTOR_TOKEN_ENCRYPTION_KEY")); encodedKey != "" {
		key, err := base64.StdEncoding.DecodeString(encodedKey)
		if err != nil || len(key) != 32 {
			return Config{}, errors.New("config: CONNECTOR_TOKEN_ENCRYPTION_KEY must be base64-encoded 32-byte key material")
		}
		cfg.ConnectorTokenEncryptionKey = key
	}

	if err := validate(cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func parseTrustedProxyCIDRs(key string) ([]netip.Prefix, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	prefixes := make([]netip.Prefix, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, "/") {
			prefix, err := netip.ParsePrefix(part)
			if err != nil {
				return nil, fmt.Errorf("config: invalid %s entry %q: %w", key, part, err)
			}
			prefixes = append(prefixes, prefix.Masked())
			continue
		}
		addr, err := netip.ParseAddr(part)
		if err != nil {
			return nil, fmt.Errorf("config: invalid %s entry %q: %w", key, part, err)
		}
		addr = addr.Unmap()
		prefixes = append(prefixes, netip.PrefixFrom(addr, addr.BitLen()))
	}
	return prefixes, nil
}

func csvOrEmpty(key string) []string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	values := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			values = append(values, part)
		}
	}
	return values
}

func validate(cfg Config) error {
	var errs []error

	positiveDurations := []struct {
		name  string
		value time.Duration
	}{
		{"SHUTDOWN_GRACE_PERIOD", cfg.ShutdownGrace},
		{"HTTP_READ_TIMEOUT", cfg.HTTPReadTimeout},
		{"HTTP_READ_HEADER_TIMEOUT", cfg.HTTPReadHeaderTimeout},
		{"HTTP_WRITE_TIMEOUT", cfg.HTTPWriteTimeout},
		{"HTTP_IDLE_TIMEOUT", cfg.HTTPIdleTimeout},
		{"WORKER_POLL_INTERVAL", cfg.WorkerPollWait},
	}
	for _, d := range positiveDurations {
		if d.value <= 0 {
			errs = append(errs, fmt.Errorf("config: %s must be positive, got %s", d.name, d.value))
		}
	}

	if cfg.DrainDelay < 0 {
		errs = append(errs, fmt.Errorf("config: DRAIN_DELAY must not be negative, got %s", cfg.DrainDelay))
	}
	if cfg.HTTPRateLimitRPS <= 0 || math.IsNaN(cfg.HTTPRateLimitRPS) || math.IsInf(cfg.HTTPRateLimitRPS, 0) {
		errs = append(errs, fmt.Errorf("config: HTTP_RATE_LIMIT_RPS must be positive, got %g", cfg.HTTPRateLimitRPS))
	}
	if cfg.HTTPRateLimitBurst <= 0 {
		errs = append(errs, fmt.Errorf("config: HTTP_RATE_LIMIT_BURST must be positive, got %d", cfg.HTTPRateLimitBurst))
	}
	if cfg.WorkerBatch <= 0 {
		errs = append(errs, fmt.Errorf("config: WORKER_BATCH_SIZE must be positive, got %d", cfg.WorkerBatch))
	}
	if cfg.WorkerConcurrency <= 0 || cfg.WorkerConcurrency > 32 {
		errs = append(errs, fmt.Errorf("config: WORKER_CONCURRENCY must be between 1 and 32, got %d", cfg.WorkerConcurrency))
	}
	if cfg.RetryBudgetLimit <= 0 {
		errs = append(errs, fmt.Errorf("config: RETRY_BUDGET_LIMIT must be positive, got %d", cfg.RetryBudgetLimit))
	}
	if cfg.RetryBudgetWindow <= 0 {
		errs = append(errs, fmt.Errorf("config: RETRY_BUDGET_WINDOW must be positive, got %s", cfg.RetryBudgetWindow))
	}
	if cfg.CircuitBreakerThreshold <= 0 {
		errs = append(errs, fmt.Errorf("config: CIRCUIT_BREAKER_THRESHOLD must be positive, got %d", cfg.CircuitBreakerThreshold))
	}
	if cfg.CircuitBreakerCooldown <= 0 {
		errs = append(errs, fmt.Errorf("config: CIRCUIT_BREAKER_COOLDOWN must be positive, got %s", cfg.CircuitBreakerCooldown))
	}
	if cfg.ConnectorPullInterval < 0 {
		errs = append(errs, fmt.Errorf("config: CONNECTOR_PULL_INTERVAL must not be negative, got %s", cfg.ConnectorPullInterval))
	}
	if cfg.EngineStatusToken != "" && len(cfg.EngineStatusToken) < 32 {
		errs = append(errs, errors.New("config: ENGINE_STATUS_AUTH_TOKEN must be at least 32 bytes when set"))
	}

	return errors.Join(errs...)
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func intOrDefault(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func floatOrDefault(key string, fallback float64) float64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return fallback
	}
	return n
}

func strictIntOrDefault(key string, fallback int) (int, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("config: invalid %s: %w", key, err)
	}
	return parsed, nil
}

func strictFloatOrDefault(key string, fallback float64) (float64, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, fmt.Errorf("config: invalid %s: %w", key, err)
	}
	return parsed, nil
}

func strictDurationOrDefault(key string, fallback time.Duration) (time.Duration, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("config: invalid %s: %w", key, err)
	}
	return parsed, nil
}
