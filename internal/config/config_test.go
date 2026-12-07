package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadEngineStatusServiceSettings(t *testing.T) {
	clearLifecycleEnv(t)
	t.Setenv("ENGINE_DB_DSN", "postgres://worker@engine/accountant_engine")
	cfg, err := Load("accountant-integration-admin")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.EngineStatusBaseURL != "" || cfg.EngineStatusToken != "" {
		t.Fatalf("engine status settings = %q %q; want empty without explicit config", cfg.EngineStatusBaseURL, cfg.EngineStatusToken)
	}
	if cfg.EngineDSN != "postgres://worker@engine/accountant_engine" {
		t.Fatalf("worker engine DSN = %q", cfg.EngineDSN)
	}

	t.Setenv("ENGINE_STATUS_BASE_URL", "https://worker.internal:8081")
	t.Setenv("ENGINE_STATUS_AUTH_TOKEN", "01234567890123456789012345678901")
	cfg, err = Load("accountant-integration-admin")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.EngineStatusBaseURL != "https://worker.internal:8081" ||
		cfg.EngineStatusToken != "01234567890123456789012345678901" {
		t.Fatalf("engine status settings = %q / %q", cfg.EngineStatusBaseURL, cfg.EngineStatusToken)
	}
}

func TestLoadRejectsShortEngineStatusToken(t *testing.T) {
	clearLifecycleEnv(t)
	t.Setenv("ENGINE_STATUS_AUTH_TOKEN", "too-short")
	if _, err := Load("accountant-integration-admin"); err == nil {
		t.Fatal("Load() accepted a short ENGINE_STATUS_AUTH_TOKEN")
	}
}

// clearLifecycleEnv removes every variable that Load reads so each test sees
// deterministic defaults instead of the developer's shell environment.
func clearLifecycleEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"APP_ENV",
		"HTTP_ADDR",
		"INTEGRATION_DB_DSN",
		"ENGINE_DB_DSN",
		"ENGINE_STATUS_BASE_URL",
		"ENGINE_STATUS_AUTH_TOKEN",
		"OUTBOX_HMAC_SECRET",
		"OUTBOX_ALLOWED_HOSTS",
		"SHUTDOWN_GRACE_PERIOD",
		"HTTP_READ_TIMEOUT",
		"HTTP_READ_HEADER_TIMEOUT",
		"HTTP_WRITE_TIMEOUT",
		"HTTP_IDLE_TIMEOUT",
		"HTTP_RATE_LIMIT_RPS",
		"HTTP_RATE_LIMIT_BURST",
		"HTTP_TRUSTED_PROXY_CIDRS",
		"DRAIN_DELAY",
		"WORKER_HEALTH_ADDR",
		"WORKER_POLL_INTERVAL",
		"WORKER_BATCH_SIZE",
		"WORKER_CONCURRENCY",
		"RETRY_BUDGET_LIMIT",
		"RETRY_BUDGET_WINDOW",
		"CIRCUIT_BREAKER_THRESHOLD",
		"CIRCUIT_BREAKER_COOLDOWN",
		"CONNECTOR_PULL_INTERVAL",
		"CONNECTOR_TOKEN_ENCRYPTION_KEY",
		"LOG_LEVEL",
	} {
		t.Setenv(key, "")
	}
}

func TestLoadReliabilityLimits(t *testing.T) {
	clearLifecycleEnv(t)
	t.Setenv("RETRY_BUDGET_LIMIT", "25")
	t.Setenv("RETRY_BUDGET_WINDOW", "30s")
	t.Setenv("CIRCUIT_BREAKER_THRESHOLD", "4")
	t.Setenv("CIRCUIT_BREAKER_COOLDOWN", "45s")
	cfg, err := Load("test-service")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RetryBudgetLimit != 25 || cfg.RetryBudgetWindow != 30*time.Second ||
		cfg.CircuitBreakerThreshold != 4 || cfg.CircuitBreakerCooldown != 45*time.Second {
		t.Fatalf("reliability settings = %#v", cfg)
	}
}

func TestLoadRejectsInvalidReliabilityLimits(t *testing.T) {
	for _, test := range []struct {
		name, variable, value string
	}{
		{name: "zero retry limit", variable: "RETRY_BUDGET_LIMIT", value: "0"},
		{name: "invalid retry limit", variable: "RETRY_BUDGET_LIMIT", value: "many"},
		{name: "negative retry window", variable: "RETRY_BUDGET_WINDOW", value: "-1s"},
		{name: "invalid retry window", variable: "RETRY_BUDGET_WINDOW", value: "soon"},
		{name: "zero circuit threshold", variable: "CIRCUIT_BREAKER_THRESHOLD", value: "0"},
		{name: "invalid circuit threshold", variable: "CIRCUIT_BREAKER_THRESHOLD", value: "many"},
		{name: "negative circuit cooldown", variable: "CIRCUIT_BREAKER_COOLDOWN", value: "-1s"},
		{name: "invalid circuit cooldown", variable: "CIRCUIT_BREAKER_COOLDOWN", value: "soon"},
	} {
		t.Run(test.name, func(t *testing.T) {
			clearLifecycleEnv(t)
			t.Setenv(test.variable, test.value)
			if _, err := Load("test-service"); err == nil {
				t.Fatal("Load() succeeded with invalid reliability configuration")
			}
		})
	}
}

func TestLoadConnectorRuntimeSettings(t *testing.T) {
	clearLifecycleEnv(t)
	t.Setenv("CONNECTOR_PULL_INTERVAL", "45s")
	t.Setenv("CONNECTOR_TOKEN_ENCRYPTION_KEY", "MDEyMzQ1Njc4OTAxMjM0NTY3ODkwMTIzNDU2Nzg5MDE=")

	cfg, err := Load("test-service")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ConnectorPullInterval != 45*time.Second || string(cfg.ConnectorTokenEncryptionKey) != "01234567890123456789012345678901" {
		t.Fatalf("connector config interval=%s key-length=%d", cfg.ConnectorPullInterval, len(cfg.ConnectorTokenEncryptionKey))
	}
}

func TestLoadRejectsInvalidConnectorRuntimeSettings(t *testing.T) {
	for _, test := range []struct {
		name, variable, value string
	}{
		{name: "negative interval", variable: "CONNECTOR_PULL_INTERVAL", value: "-1s"},
		{name: "invalid interval", variable: "CONNECTOR_PULL_INTERVAL", value: "not-a-duration"},
		{name: "invalid key", variable: "CONNECTOR_TOKEN_ENCRYPTION_KEY", value: "short"},
	} {
		t.Run(test.name, func(t *testing.T) {
			clearLifecycleEnv(t)
			t.Setenv(test.variable, test.value)
			if _, err := Load("test-service"); err == nil {
				t.Fatal("Load() succeeded with invalid connector runtime configuration")
			}
		})
	}
}

func TestLoadDefaultsForLocal(t *testing.T) {
	clearLifecycleEnv(t)

	cfg, err := Load("test-service")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.AppEnv != "local" {
		t.Errorf("AppEnv = %q, want local", cfg.AppEnv)
	}
	if cfg.OutboxRequireHTTPS {
		t.Error("OutboxRequireHTTPS = true, want false for local")
	}
	if cfg.HTTPReadTimeout != 5*time.Second {
		t.Errorf("HTTPReadTimeout = %s, want 5s", cfg.HTTPReadTimeout)
	}
	if cfg.HTTPReadHeaderTimeout != 2*time.Second {
		t.Errorf("HTTPReadHeaderTimeout = %s, want 2s", cfg.HTTPReadHeaderTimeout)
	}
	if cfg.HTTPWriteTimeout != 10*time.Second {
		t.Errorf("HTTPWriteTimeout = %s, want 10s", cfg.HTTPWriteTimeout)
	}
	if cfg.HTTPIdleTimeout != 120*time.Second {
		t.Errorf("HTTPIdleTimeout = %s, want 120s", cfg.HTTPIdleTimeout)
	}
	if cfg.HTTPRateLimitRPS != 20 || cfg.HTTPRateLimitBurst != 40 {
		t.Errorf("rate limit defaults = rps=%g burst=%d", cfg.HTTPRateLimitRPS, cfg.HTTPRateLimitBurst)
	}
	if cfg.DrainDelay != 0 {
		t.Errorf("DrainDelay = %s, want 0s for local", cfg.DrainDelay)
	}
	if cfg.WorkerHealthAddr != "" {
		t.Errorf("WorkerHealthAddr = %q, want empty (disabled) by default", cfg.WorkerHealthAddr)
	}
	if cfg.WorkerConcurrency != 1 {
		t.Errorf("WorkerConcurrency = %d, want 1 by default", cfg.WorkerConcurrency)
	}
}

func TestLoadProductionDrainDefault(t *testing.T) {
	clearLifecycleEnv(t)
	t.Setenv("APP_ENV", "production")

	cfg, err := Load("test-service")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.DrainDelay != 5*time.Second {
		t.Errorf("DrainDelay = %s, want 5s for production", cfg.DrainDelay)
	}
	if !cfg.OutboxRequireHTTPS {
		t.Error("OutboxRequireHTTPS = false, want true for production")
	}
}

func TestLoadOutboxAllowedHostsAndDevelopmentHTTPSPolicy(t *testing.T) {
	clearLifecycleEnv(t)
	t.Setenv("APP_ENV", "development")
	t.Setenv("OUTBOX_ALLOWED_HOSTS", " receiver.example.test,api.example.test ")

	cfg, err := Load("test-service")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.OutboxRequireHTTPS {
		t.Error("OutboxRequireHTTPS = true, want false for development")
	}
	if len(cfg.OutboxAllowedHosts) != 2 || cfg.OutboxAllowedHosts[0] != "receiver.example.test" || cfg.OutboxAllowedHosts[1] != "api.example.test" {
		t.Errorf("OutboxAllowedHosts = %#v", cfg.OutboxAllowedHosts)
	}
}

func TestLoadHTTPRateLimitSettings(t *testing.T) {
	clearLifecycleEnv(t)
	t.Setenv("HTTP_RATE_LIMIT_RPS", "12.5")
	t.Setenv("HTTP_RATE_LIMIT_BURST", "25")

	cfg, err := Load("test-service")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.HTTPRateLimitRPS != 12.5 || cfg.HTTPRateLimitBurst != 25 {
		t.Fatalf("rate limit settings = rps=%g burst=%d", cfg.HTTPRateLimitRPS, cfg.HTTPRateLimitBurst)
	}
}

func TestLoadRejectsInvalidHTTPRateLimitSettings(t *testing.T) {
	for _, test := range []struct {
		name, variable, value string
	}{
		{name: "zero rps", variable: "HTTP_RATE_LIMIT_RPS", value: "0"},
		{name: "invalid rps", variable: "HTTP_RATE_LIMIT_RPS", value: "many"},
		{name: "zero burst", variable: "HTTP_RATE_LIMIT_BURST", value: "0"},
		{name: "invalid burst", variable: "HTTP_RATE_LIMIT_BURST", value: "many"},
	} {
		t.Run(test.name, func(t *testing.T) {
			clearLifecycleEnv(t)
			t.Setenv(test.variable, test.value)
			if _, err := Load("test-service"); err == nil {
				t.Fatal("Load() succeeded with invalid rate limit configuration")
			}
		})
	}
}

func TestLoadExplicitTimeouts(t *testing.T) {
	clearLifecycleEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("HTTP_READ_TIMEOUT", "7s")
	t.Setenv("HTTP_READ_HEADER_TIMEOUT", "3s")
	t.Setenv("HTTP_WRITE_TIMEOUT", "12s")
	t.Setenv("HTTP_IDLE_TIMEOUT", "90s")
	t.Setenv("DRAIN_DELAY", "0s")

	cfg, err := Load("test-service")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.HTTPReadTimeout != 7*time.Second {
		t.Errorf("HTTPReadTimeout = %s, want 7s", cfg.HTTPReadTimeout)
	}
	if cfg.HTTPReadHeaderTimeout != 3*time.Second {
		t.Errorf("HTTPReadHeaderTimeout = %s, want 3s", cfg.HTTPReadHeaderTimeout)
	}
	if cfg.HTTPWriteTimeout != 12*time.Second {
		t.Errorf("HTTPWriteTimeout = %s, want 12s", cfg.HTTPWriteTimeout)
	}
	if cfg.HTTPIdleTimeout != 90*time.Second {
		t.Errorf("HTTPIdleTimeout = %s, want 90s", cfg.HTTPIdleTimeout)
	}
	if cfg.DrainDelay != 0 {
		t.Errorf("DrainDelay = %s, want explicit 0s", cfg.DrainDelay)
	}
}

func TestLoadWorkerHealthAddr(t *testing.T) {
	clearLifecycleEnv(t)
	t.Setenv("WORKER_HEALTH_ADDR", " :8081 ")

	cfg, err := Load("test-service")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.WorkerHealthAddr != ":8081" {
		t.Errorf("WorkerHealthAddr = %q, want :8081", cfg.WorkerHealthAddr)
	}
}

func TestLoadRejectsNegativeDurations(t *testing.T) {
	tests := []struct {
		name    string
		key     string
		value   string
		wantErr string
	}{
		{name: "read timeout", key: "HTTP_READ_TIMEOUT", value: "-1s", wantErr: "HTTP_READ_TIMEOUT"},
		{name: "read header timeout", key: "HTTP_READ_HEADER_TIMEOUT", value: "-1s", wantErr: "HTTP_READ_HEADER_TIMEOUT"},
		{name: "write timeout", key: "HTTP_WRITE_TIMEOUT", value: "-1s", wantErr: "HTTP_WRITE_TIMEOUT"},
		{name: "idle timeout", key: "HTTP_IDLE_TIMEOUT", value: "-1s", wantErr: "HTTP_IDLE_TIMEOUT"},
		{name: "shutdown grace", key: "SHUTDOWN_GRACE_PERIOD", value: "-1s", wantErr: "SHUTDOWN_GRACE_PERIOD"},
		{name: "drain delay", key: "DRAIN_DELAY", value: "-1s", wantErr: "DRAIN_DELAY"},
		{name: "worker poll wait", key: "WORKER_POLL_INTERVAL", value: "-1s", wantErr: "WORKER_POLL_INTERVAL"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearLifecycleEnv(t)
			t.Setenv(tt.key, tt.value)

			_, err := Load("test-service")
			if err == nil {
				t.Fatalf("Load() error = nil, want error containing %q", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Load() error = %q, want it to mention %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadRejectsInvalidDurationSyntax(t *testing.T) {
	tests := []struct {
		name string
		key  string
	}{
		{name: "shutdown grace", key: "SHUTDOWN_GRACE_PERIOD"},
		{name: "read timeout", key: "HTTP_READ_TIMEOUT"},
		{name: "read header timeout", key: "HTTP_READ_HEADER_TIMEOUT"},
		{name: "write timeout", key: "HTTP_WRITE_TIMEOUT"},
		{name: "idle timeout", key: "HTTP_IDLE_TIMEOUT"},
		{name: "drain delay", key: "DRAIN_DELAY"},
		{name: "worker poll wait", key: "WORKER_POLL_INTERVAL"},
		{name: "retry budget window", key: "RETRY_BUDGET_WINDOW"},
		{name: "circuit breaker cooldown", key: "CIRCUIT_BREAKER_COOLDOWN"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearLifecycleEnv(t)
			t.Setenv(tt.key, "not-a-duration")

			_, err := Load("test-service")
			if err == nil {
				t.Fatalf("Load() error = nil, want error containing %q", tt.key)
			}
			if !strings.Contains(err.Error(), tt.key) {
				t.Errorf("Load() error = %q, want it to mention %q", err, tt.key)
			}
		})
	}
}

func TestLoadRejectsZeroHTTPTimeouts(t *testing.T) {
	clearLifecycleEnv(t)
	t.Setenv("HTTP_READ_TIMEOUT", "0s")

	_, err := Load("test-service")
	if err == nil {
		t.Fatal("Load() error = nil, want error for zero HTTP_READ_TIMEOUT")
	}
	if !strings.Contains(err.Error(), "HTTP_READ_TIMEOUT") {
		t.Errorf("Load() error = %q, want it to mention HTTP_READ_TIMEOUT", err)
	}
}

func TestLoadRejectsInvalidWorkerBatch(t *testing.T) {
	clearLifecycleEnv(t)
	t.Setenv("WORKER_BATCH_SIZE", "0")

	_, err := Load("test-service")
	if err == nil {
		t.Fatal("Load() error = nil, want error for zero WORKER_BATCH_SIZE")
	}
	if !strings.Contains(err.Error(), "WORKER_BATCH_SIZE") {
		t.Errorf("Load() error = %q, want it to mention WORKER_BATCH_SIZE", err)
	}
}

func TestLoadWorkerConcurrency(t *testing.T) {
	clearLifecycleEnv(t)
	t.Setenv("WORKER_CONCURRENCY", "4")

	cfg, err := Load("test-service")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.WorkerConcurrency != 4 {
		t.Fatalf("WorkerConcurrency = %d, want 4", cfg.WorkerConcurrency)
	}
}

func TestLoadRejectsInvalidWorkerConcurrency(t *testing.T) {
	for _, value := range []string{"0", "33", "many", "-1"} {
		t.Run(value, func(t *testing.T) {
			clearLifecycleEnv(t)
			t.Setenv("WORKER_CONCURRENCY", value)
			if _, err := Load("test-service"); err == nil {
				t.Fatalf("Load() succeeded with WORKER_CONCURRENCY=%q", value)
			}
		})
	}
}

func TestLoadTrustedProxyCIDRs(t *testing.T) {
	clearLifecycleEnv(t)
	t.Setenv("HTTP_TRUSTED_PROXY_CIDRS", " 10.0.0.0/8 , 127.0.0.1 , ::1/128 ")

	cfg, err := Load("test-service")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(cfg.HTTPTrustedProxyCIDRs) != 3 {
		t.Fatalf("HTTPTrustedProxyCIDRs len = %d, want 3 (%v)", len(cfg.HTTPTrustedProxyCIDRs), cfg.HTTPTrustedProxyCIDRs)
	}
	want := []string{"10.0.0.0/8", "127.0.0.1/32", "::1/128"}
	for i, prefix := range cfg.HTTPTrustedProxyCIDRs {
		if prefix.String() != want[i] {
			t.Errorf("HTTPTrustedProxyCIDRs[%d] = %q, want %q", i, prefix.String(), want[i])
		}
	}
}

func TestLoadRejectsInvalidTrustedProxyCIDRs(t *testing.T) {
	for _, test := range []struct {
		name  string
		value string
	}{
		{name: "invalid cidr", value: "10.0.0.0/99"},
		{name: "invalid ip", value: "not-an-ip"},
		{name: "mixed valid and invalid", value: "127.0.0.1/32,invalid-cidr"},
	} {
		t.Run(test.name, func(t *testing.T) {
			clearLifecycleEnv(t)
			t.Setenv("HTTP_TRUSTED_PROXY_CIDRS", test.value)
			_, err := Load("test-service")
			if err == nil {
				t.Fatal("Load() error = nil, want error for invalid HTTP_TRUSTED_PROXY_CIDRS")
			}
			if !strings.Contains(err.Error(), "HTTP_TRUSTED_PROXY_CIDRS") {
				t.Errorf("Load() error = %q, want it to mention HTTP_TRUSTED_PROXY_CIDRS", err)
			}
		})
	}
}
