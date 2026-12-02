package lifecycle

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
)

// =============================================================================
// Phase 1: Initialization
// =============================================================================
// Initialize all dependencies BEFORE starting the server.
// If any critical dependency fails, exit immediately.
// Order: config → logger → database → cache → services
// =============================================================================

// Config holds the application configuration loaded from environment or files.
type Config struct {
	Port            string
	DatabaseDSN     string
	ShutdownTimeout int // seconds
	DrainTimeout    int // seconds
}

// LoadConfig reads configuration from environment variables.
// In production, consider using a config file or secret manager.
func LoadConfig() (*Config, error) {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	dsn := os.Getenv("DATABASE_DSN")
	if dsn == "" {
		return nil, fmt.Errorf("DATABASE_DSN environment variable is required")
	}

	return &Config{
		Port:            port,
		DatabaseDSN:     dsn,
		ShutdownTimeout: 10,
		DrainTimeout:    5,
	}, nil
}

// Dependency represents any infrastructure client (e.g. pgxpool, Redis, HTTP client)
// without coupling the server lifecycle to a specific driver like database/sql.
type Dependency interface {
	io.Closer
	Ping(ctx context.Context) error
}

// Dependencies holds all initialized dependencies.
// Created in order, closed in REVERSE order during cleanup.
type Dependencies struct {
	Logger  *slog.Logger
	Primary Dependency
	// Add more driver-agnostic ports as needed:
	// Cache  Dependency
	// Queue  io.Closer
}

// InitDependencies creates all dependencies in the correct order using the
// provided connector function. If any critical dependency fails, return an
// error — do NOT start the server.
func InitDependencies(ctx context.Context, cfg *Config, connect func(context.Context, string) (Dependency, error)) (*Dependencies, error) {
	// 1. Logger (first — everything else logs through it)
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	// 2. Primary dependency (e.g. pgxpool, gRPC/HTTP gateway, etc.)
	var primary Dependency
	if connect != nil {
		dep, err := connect(ctx, cfg.DatabaseDSN)
		if err != nil {
			return nil, fmt.Errorf("failed to initialize primary dependency: %w", err)
		}
		if err := dep.Ping(ctx); err != nil {
			_ = dep.Close()
			return nil, fmt.Errorf("failed to ping primary dependency: %w", err)
		}
		primary = dep
	}

	logger.Info("all dependencies initialized successfully")

	return &Dependencies{
		Logger:  logger,
		Primary: primary,
	}, nil
}

// Close releases all dependencies in REVERSE order of creation.
func (d *Dependencies) Close() {
	// Close in reverse: Primary → Logger
	if d.Primary != nil {
		if err := d.Primary.Close(); err != nil {
			d.Logger.Error("failed to close primary dependency", "error", err)
		} else {
			d.Logger.Info("primary dependency closed")
		}
	}

	d.Logger.Info("all dependencies closed")
}
