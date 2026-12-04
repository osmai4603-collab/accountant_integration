package config

import (
	"encoding/base64"
	"errors"
	"fmt"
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

	// DrainDelay is the pause between marking the process as not-ready and
	// calling http.Server.Shutdown, giving load balancers time to stop routing.
	DrainDelay time.Duration

	// WorkerHealthAddr enables the optional worker health server. Empty means
	// disabled, which avoids colliding with cmd/api's HTTP_ADDR locally.
	WorkerHealthAddr string

	WorkerPollWait              time.Duration
	WorkerBatch                 int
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
		AppEnv:                appEnv,
		ServiceName:           serviceName,
		HTTPAddr:              envOrDefault("HTTP_ADDR", ":8080"),
		IntegrationDSN:        os.Getenv("INTEGRATION_DB_DSN"),
		EngineDSN:             os.Getenv("ENGINE_DB_DSN"),
		AdminTokenHMACSecret:  os.Getenv("ADMIN_TOKEN_HMAC_SECRET"),
		OutboxHMACSecret:      os.Getenv("OUTBOX_HMAC_SECRET"),
		OutboxRequireHTTPS:    appEnv != "local" && appEnv != "development" && appEnv != "test",
		OutboxAllowedHosts:    csvOrEmpty("OUTBOX_ALLOWED_HOSTS"),
		ShutdownGrace:         durationOrDefault("SHUTDOWN_GRACE_PERIOD", 15*time.Second),
		HTTPReadTimeout:       durationOrDefault("HTTP_READ_TIMEOUT", 5*time.Second),
		HTTPReadHeaderTimeout: durationOrDefault("HTTP_READ_HEADER_TIMEOUT", 2*time.Second),
		HTTPWriteTimeout:      durationOrDefault("HTTP_WRITE_TIMEOUT", 10*time.Second),
		HTTPIdleTimeout:       durationOrDefault("HTTP_IDLE_TIMEOUT", 120*time.Second),
		DrainDelay:            durationOrDefault("DRAIN_DELAY", drainDefault),
		WorkerHealthAddr:      strings.TrimSpace(os.Getenv("WORKER_HEALTH_ADDR")),
		WorkerPollWait:        durationOrDefault("WORKER_POLL_INTERVAL", 2*time.Second),
		WorkerBatch:           intOrDefault("WORKER_BATCH_SIZE", 50),
		UFISEventTypes:        csvOrEmpty("UFIS_EVENT_TYPES"),
		LogLevel:              envOrDefault("LOG_LEVEL", "info"),
	}
	var err error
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
	if cfg.WorkerBatch <= 0 {
		errs = append(errs, fmt.Errorf("config: WORKER_BATCH_SIZE must be positive, got %d", cfg.WorkerBatch))
	}
	if cfg.ConnectorPullInterval < 0 {
		errs = append(errs, fmt.Errorf("config: CONNECTOR_PULL_INTERVAL must not be negative, got %s", cfg.ConnectorPullInterval))
	}

	return errors.Join(errs...)
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func durationOrDefault(key string, fallback time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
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
