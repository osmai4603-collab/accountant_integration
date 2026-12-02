package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/osmai4603-collab/accountant_integration/internal/config"
)

// CleanupFunc releases one resource. Cleanup functions are registered in
// creation order and executed in reverse order of creation.
type CleanupFunc func(ctx context.Context) error

// Lifecycle owns one HTTP server and its shutdown sequence.
type Lifecycle struct {
	cfg     config.Config
	logger  *slog.Logger
	handler http.Handler
	health  *HealthRegistry
	cleanup []CleanupFunc
}

// New builds a Lifecycle. Nil logger, handler and health values are replaced by
// safe defaults so callers cannot accidentally run a nil-dependent server.
func New(cfg config.Config, logger *slog.Logger, handler http.Handler, health *HealthRegistry, cleanup ...CleanupFunc) *Lifecycle {
	if logger == nil {
		logger = slog.Default()
	}
	if handler == nil {
		handler = http.NewServeMux()
	}
	if health == nil {
		health = NewHealthRegistry(cfg.ServiceName, nil)
	}
	return &Lifecycle{
		cfg:     cfg,
		logger:  logger,
		handler: handler,
		health:  health,
		cleanup: cleanup,
	}
}

// NewServer builds the http.Server with every lifecycle timeout configured.
func (l *Lifecycle) NewServer() *http.Server {
	return &http.Server{
		Addr:              l.cfg.HTTPAddr,
		Handler:           l.handler,
		ReadTimeout:       l.cfg.HTTPReadTimeout,
		ReadHeaderTimeout: l.cfg.HTTPReadHeaderTimeout,
		WriteTimeout:      l.cfg.HTTPWriteTimeout,
		IdleTimeout:       l.cfg.HTTPIdleTimeout,
	}
}

// Run binds the configured address and serves until ctx is cancelled or the
// listener fails. Cleanup runs even when binding fails.
func (l *Lifecycle) Run(ctx context.Context) error {
	listener, err := net.Listen("tcp", l.cfg.HTTPAddr)
	if err != nil {
		l.logger.Error("failed to bind HTTP listener", "addr", l.cfg.HTTPAddr, "error", err)
		return errors.Join(err, l.runCleanup())
	}
	return l.Serve(ctx, listener)
}

// Serve runs the HTTP server on an existing listener. It implements the
// startup, serving, drain, graceful shutdown and cleanup phases. Cancelling ctx
// triggers the same drain sequence as an OS termination signal.
func (l *Lifecycle) Serve(ctx context.Context, listener net.Listener) error {
	srv := l.NewServer()

	serveErrCh := make(chan error, 1)
	go func() {
		err := srv.Serve(listener)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErrCh <- err
			return
		}
		serveErrCh <- nil
	}()

	l.health.MarkStarted()
	l.health.MarkReady()
	l.logger.Info("HTTP server running",
		"addr", listener.Addr().String(),
		"env", l.cfg.AppEnv,
	)

	var runErr error
	shutdownRequested := false
	select {
	case <-ctx.Done():
		shutdownRequested = true
	case err := <-serveErrCh:
		if err != nil {
			l.logger.Error("HTTP server terminated unexpectedly", "error", err)
			runErr = err
		}
	}

	if shutdownRequested {
		l.logger.Info("shutdown signal received; entering drain phase")
		l.health.BeginDrain()
		if l.cfg.DrainDelay > 0 {
			l.logger.Info("waiting for load balancer to stop routing", "delay", l.cfg.DrainDelay.String())
			timer := time.NewTimer(l.cfg.DrainDelay)
			<-timer.C
		}
	} else {
		l.health.BeginDrain()
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), l.shutdownGrace())
	defer cancelShutdown()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		l.logger.Error("graceful shutdown failed", "error", err)
		runErr = errors.Join(runErr, err)
	} else {
		l.logger.Info("HTTP server stopped gracefully")
	}

	return errors.Join(runErr, l.runCleanup())
}

func (l *Lifecycle) shutdownGrace() time.Duration {
	if l.cfg.ShutdownGrace > 0 {
		return l.cfg.ShutdownGrace
	}
	return 15 * time.Second
}

func (l *Lifecycle) runCleanup() error {
	if len(l.cleanup) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), l.shutdownGrace())
	defer cancel()
	return RunCleanup(ctx, l.logger, l.cleanup...)
}

// RunCleanup executes cleanup functions in reverse order. It attempts every
// step even when an earlier step fails and joins the resulting errors.
func RunCleanup(ctx context.Context, logger *slog.Logger, cleanup ...CleanupFunc) error {
	if logger == nil {
		logger = slog.Default()
	}

	var errs []error
	for i := len(cleanup) - 1; i >= 0; i-- {
		fn := cleanup[i]
		if fn == nil {
			continue
		}
		if err := fn(ctx); err != nil {
			logger.Error("cleanup step failed", "step", i, "error", err)
			errs = append(errs, fmt.Errorf("cleanup step %d: %w", i, err))
		}
	}
	return errors.Join(errs...)
}

// RunHTTPServer is the standard entrypoint for API-style binaries. It captures
// SIGINT and SIGTERM, then runs the complete lifecycle.
func RunHTTPServer(ctx context.Context, cfg config.Config, logger *slog.Logger, handler http.Handler, health *HealthRegistry, cleanup ...CleanupFunc) error {
	signalCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	return New(cfg, logger, handler, health, cleanup...).Run(signalCtx)
}
