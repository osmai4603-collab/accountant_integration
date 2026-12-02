package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// =============================================================================
// Complete Production-Ready Server Lifecycle
// =============================================================================
// This file combines ALL 7 phases into a single, production-ready example.
//
// Phase 1: Initialization  → Load config, create dependencies
// Phase 2: Configuration   → Set server timeouts and TLS
// Phase 3: Startup         → Non-blocking ListenAndServe in goroutine
// Phase 4: Serving         → Health checks: /livez, /readyz
// Phase 5: Drain           → Mark not-ready, wait for LB removal
// Phase 6: Graceful Shutdown → server.Shutdown(ctx) with timeout
// Phase 7: Cleanup         → Close DB, workers, files (reverse order)
//
// All patterns follow official Go documentation:
//   - https://pkg.go.dev/net/http#Server
//   - https://pkg.go.dev/net/http#Server.Shutdown
//   - https://pkg.go.dev/os/signal#NotifyContext
//   - https://pkg.go.dev/context
//   - https://pkg.go.dev/sync#WaitGroup
// =============================================================================

// ReadinessCheck verifies a critical dependency (e.g. pgxpool.Ping, cache, etc.).
type ReadinessCheck func(ctx context.Context) error

// App holds all bootstrapped dependencies and the configured HTTP server.
// Constructed in bootstrap(); executed in Run(ctx).
type App struct {
	cfg     *config
	logger  *slog.Logger
	health  *healthChecker
	srv     *http.Server
	wm      *workerManager
	cleanup []func()
}

func main() {
	app, err := bootstrap()
	if err != nil {
		slog.New(slog.NewJSONHandler(os.Stdout, nil)).
			Error("bootstrap failed", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,    // SIGINT (Ctrl+C)
		syscall.SIGTERM, // SIGTERM (Kubernetes, systemd)
	)
	defer stop()

	if err := app.Run(ctx); err != nil {
		app.logger.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}

// =============================================================================
// STAGE A: Bootstrap (Phases 1 & 2) — No network listen, no goroutines
// =============================================================================

func bootstrap() (*App, error) {
	// ─────────────────────────────────────────────────────────────────────
	// PHASE 1: Initialization
	// ─────────────────────────────────────────────────────────────────────

	// 1a. Create the logger first — everything else uses it.
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	// 1b. Load configuration.
	cfg := loadConfig()

	// 1c. Initialize critical dependencies (e.g. pgxpool, Redis, external clients)
	// via driver-agnostic ports/callbacks. If this fails, return error immediately —
	// never start a broken server.
	var cleanup []func()
	readinessCheck, closeDep, err := initPrimaryDependency(cfg.DatabaseDSN)
	if err != nil {
		return nil, fmt.Errorf("initialize dependency: %w", err)
	}
	if closeDep != nil {
		cleanup = append(cleanup, func() {
			if err := closeDep(); err != nil {
				logger.Error("failed to close primary dependency", "error", err)
			} else {
				logger.Info("primary dependency closed")
			}
		})
	}
	logger.Info("dependencies initialized")

	// ─────────────────────────────────────────────────────────────────────
	// PHASE 2: Configuration
	// ─────────────────────────────────────────────────────────────────────

	// 2a. Create the health checker.
	health := &healthChecker{check: readinessCheck}

	// 2b. Create the router and register handlers.
	mux := http.NewServeMux()
	mux.HandleFunc("GET /livez", health.handleLiveness)
	mux.HandleFunc("GET /readyz", health.handleReadiness)
	mux.HandleFunc("GET /", handleRoot)

	// 2c. Create the server with ALL timeouts configured.
	// NEVER use a zero-value http.Server in production.
	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           mux,
		ReadTimeout:       5 * time.Second,
		ReadHeaderTimeout: 2 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20, // 1 MB
	}

	wm := newWorkerManager(logger)

	return &App{
		cfg:     cfg,
		logger:  logger,
		health:  health,
		srv:     srv,
		wm:      wm,
		cleanup: cleanup,
	}, nil
}

// =============================================================================
// STAGE B: Run (Phases 3–7) — Operates on an already-bootstrapped App
// =============================================================================

func (a *App) Run(ctx context.Context) error {
	// ─────────────────────────────────────────────────────────────────────
	// PHASE 3: Startup (Synchronous Pre-Binding + Non-blocking Serve)
	// ─────────────────────────────────────────────────────────────────────

	// 3a. Bind TCP listener synchronously first so port conflicts fail fast
	// before launching background workers or claiming readiness.
	ln, err := net.Listen("tcp", a.srv.Addr)
	if err != nil {
		for i := len(a.cleanup) - 1; i >= 0; i-- {
			a.cleanup[i]()
		}
		return fmt.Errorf("bind %s: %w", a.srv.Addr, err)
	}

	// 3b. Start background workers only after listener binding succeeds.
	a.wm.start("metrics-reporter", func(workerCtx context.Context) {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-workerCtx.Done():
				return
			case <-ticker.C:
				a.logger.Info("reporting metrics...")
			}
		}
	})

	// 3c. Start the HTTP server on the pre-bound listener in a goroutine.
	serverErr := make(chan error, 1)
	go func() {
		a.logger.Info("server starting", "addr", ln.Addr().String())
		if err := a.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	// 3c. Mark the server as ready after startup.
	a.health.markReady()
	a.logger.Info("server is ready to accept traffic")

	// ─────────────────────────────────────────────────────────────────────
	// PHASE 4: Serving (wait for signal or error)
	// ─────────────────────────────────────────────────────────────────────
	var runErr error
	shutdownRequested := false
	select {
	case err := <-serverErr:
		a.logger.Error("server failed", "error", err)
		runErr = err
	case <-ctx.Done():
		a.logger.Info("shutdown signal received")
		shutdownRequested = true
	}

	// ─────────────────────────────────────────────────────────────────────
	// PHASE 5: Drain
	// ─────────────────────────────────────────────────────────────────────
	a.health.markNotReady()
	a.logger.Info("drain phase: marked as not ready")

	if shutdownRequested && a.cfg.DrainSeconds > 0 {
		drainTimeout := time.Duration(a.cfg.DrainSeconds) * time.Second
		a.logger.Info("drain phase: waiting for LB to update", "timeout", drainTimeout)
		time.Sleep(drainTimeout)
	}

	// ─────────────────────────────────────────────────────────────────────
	// PHASE 6: Graceful Shutdown
	// ─────────────────────────────────────────────────────────────────────
	shutdownTimeout := time.Duration(a.cfg.ShutdownSeconds) * time.Second
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer shutdownCancel()

	a.logger.Info("graceful shutdown starting", "timeout", shutdownTimeout)
	if err := a.srv.Shutdown(shutdownCtx); err != nil {
		a.logger.Error("graceful shutdown failed — forcing close", "error", err)
		_ = a.srv.Close()
		runErr = errors.Join(runErr, err)
	} else {
		a.logger.Info("graceful shutdown completed")
	}

	// ─────────────────────────────────────────────────────────────────────
	// PHASE 7: Cleanup (reverse order of creation)
	// ─────────────────────────────────────────────────────────────────────
	a.wm.stopAll()
	for i := len(a.cleanup) - 1; i >= 0; i-- {
		a.cleanup[i]()
	}

	a.logger.Info("server exited cleanly")
	return runErr
}

// ─────────────────────────────────────────────────────────────────────────────
// Supporting Types and Functions
// ─────────────────────────────────────────────────────────────────────────────

// config holds application configuration.
type config struct {
	Port            string
	DatabaseDSN     string
	ShutdownSeconds int
	DrainSeconds    int
}

func loadConfig() *config {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	return &config{
		Port:            port,
		DatabaseDSN:     os.Getenv("DATABASE_DSN"),
		ShutdownSeconds: 10,
		DrainSeconds:    5,
	}
}

// initPrimaryDependency demonstrates initializing an infrastructure dependency
// (such as pgxpool, Redis, or an internal store) without coupling to database/sql.
func initPrimaryDependency(dsn string) (ReadinessCheck, func() error, error) {
	if dsn == "" {
		return nil, nil, nil // No dependency configured — skip
	}
	// Replace with actual driver initialization, e.g. pgxpool.New(ctx, dsn).
	check := func(ctx context.Context) error {
		return nil
	}
	closer := func() error {
		return nil
	}
	return check, closer, nil
}

// healthChecker manages liveness and readiness state.
type healthChecker struct {
	ready atomic.Bool
	check ReadinessCheck
}

func (h *healthChecker) markReady()    { h.ready.Store(true) }
func (h *healthChecker) markNotReady() { h.ready.Store(false) }

func (h *healthChecker) handleLiveness(w http.ResponseWriter, r *http.Request) {
	// Liveness: ONLY check process health. NEVER check dependencies.
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "alive"})
}

func (h *healthChecker) handleReadiness(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if !h.ready.Load() {
		w.WriteHeader(http.StatusServiceUnavailable)
		json.NewEncoder(w).Encode(map[string]string{"status": "not_ready"})
		return
	}

	// Readiness: check critical dependencies.
	if h.check != nil {
		if err := h.check(r.Context()); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			json.NewEncoder(w).Encode(map[string]string{
				"status": "not_ready",
				"reason": "critical dependency unreachable",
			})
			return
		}
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "ready"})
}

func handleRoot(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"message": "Hello, World!",
	})
}

// workerManager manages background goroutines.
type workerManager struct {
	wg     sync.WaitGroup
	ctx    context.Context
	cancel context.CancelFunc
	logger *slog.Logger
}

func newWorkerManager(logger *slog.Logger) *workerManager {
	ctx, cancel := context.WithCancel(context.Background())
	return &workerManager{ctx: ctx, cancel: cancel, logger: logger}
}

func (wm *workerManager) start(name string, fn func(ctx context.Context)) {
	wm.wg.Add(1)
	go func() {
		defer wm.wg.Done()
		wm.logger.Info("worker started", "name", name)
		fn(wm.ctx)
		wm.logger.Info("worker stopped", "name", name)
	}()
}

func (wm *workerManager) stopAll() {
	wm.logger.Info("stopping all workers...")
	wm.cancel()
	wm.wg.Wait()
	wm.logger.Info("all workers stopped")
}
