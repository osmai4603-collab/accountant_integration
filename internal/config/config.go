package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds runtime configuration for both API and Worker processes.
type Config struct {
	AppEnv         string
	ServiceName    string
	HTTPAddr       string
	IntegrationDSN string
	EngineDSN      string
	ShutdownGrace  time.Duration
	WorkerPollWait time.Duration
	WorkerBatch    int
	LogLevel       string
}

// Load reads configuration from environment variables with safe development defaults.
func Load(serviceName string) (Config, error) {
	cfg := Config{
		AppEnv:         envOrDefault("APP_ENV", "local"),
		ServiceName:    serviceName,
		HTTPAddr:       envOrDefault("HTTP_ADDR", ":8080"),
		IntegrationDSN: os.Getenv("INTEGRATION_DB_DSN"),
		EngineDSN:      os.Getenv("ENGINE_DB_DSN"),
		ShutdownGrace:  durationOrDefault("SHUTDOWN_GRACE_PERIOD", 15*time.Second),
		WorkerPollWait: durationOrDefault("WORKER_POLL_INTERVAL", 2*time.Second),
		WorkerBatch:    intOrDefault("WORKER_BATCH_SIZE", 50),
		LogLevel:       envOrDefault("LOG_LEVEL", "info"),
	}

	if cfg.WorkerBatch <= 0 {
		return Config{}, fmt.Errorf("config: WORKER_BATCH_SIZE must be positive, got %d", cfg.WorkerBatch)
	}
	return cfg, nil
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
