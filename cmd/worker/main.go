package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/osmai4603-collab/accountant_integration/internal/config"
	"github.com/osmai4603-collab/accountant_integration/internal/observability"
	"github.com/osmai4603-collab/accountant_integration/internal/server"
)

func main() {
	if err := run(); err != nil {
		observability.NewLogger("accountant-integration-worker", "error").
			Error("Worker exited with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load("accountant-integration-worker")
	if err != nil {
		return err
	}
	logger := observability.NewLogger(cfg.ServiceName, cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Info("starting integration worker",
		"env", cfg.AppEnv,
		"poll_interval", cfg.WorkerPollWait.String(),
		"batch_size", cfg.WorkerBatch,
	)

	// TODO(Stage 5 / P2-04): Initialize IntegrationDB, EngineDB, sdk.Engine and
	// SDKGateway here, before the health server starts, so readiness reflects a
	// fully initialized worker.

	// Optional lightweight health server for Kubernetes deployments. A bind
	// failure only disables probes; it must not stop event processing.
	health := server.NewHealthRegistry(cfg.ServiceName, nil)
	healthMux := http.NewServeMux()
	health.Register(healthMux, "/livez", "/readyz", "/startupz")
	healthCfg := cfg
	healthCfg.DrainDelay = 0 // the worker registry drains explicitly below
	healthLifecycle := server.New(healthCfg, logger, healthMux, health)

	healthCtx, stopHealth := context.WithCancel(context.Background())
	defer stopHealth()
	healthDone := make(chan error, 1)
	switch {
	case cfg.WorkerHealthAddr == "":
		logger.Info("worker health server disabled; set WORKER_HEALTH_ADDR to enable probes")
		healthDone <- nil
	default:
		listener, listenErr := net.Listen("tcp", cfg.WorkerHealthAddr)
		if listenErr != nil {
			logger.Warn("worker health server disabled; failed to bind",
				"addr", cfg.WorkerHealthAddr, "error", listenErr)
			healthDone <- nil
		} else {
			go func() {
				healthDone <- healthLifecycle.Serve(healthCtx, listener)
			}()
		}
	}

	var wg sync.WaitGroup
	ticker := time.NewTicker(cfg.WorkerPollWait)
	defer ticker.Stop()

	// Batches are detached from the signal context so SIGTERM does not abort
	// work that is already in flight. They are cancelled only if the shutdown
	// grace period expires.
	batchCtx, cancelBatches := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelBatches()

runLoop:
	for {
		select {
		case <-ctx.Done():
			logger.Info("shutdown signal received; stopping new worker batches")
			break runLoop
		case <-ticker.C:
			wg.Add(1)
			go func() {
				defer wg.Done()
				processBatch(batchCtx, logger)
			}()
		}
	}

	health.BeginDrain()

	waitDone := make(chan struct{})
	go func() {
		wg.Wait()
		close(waitDone)
	}()

	graceCtx, cancelGrace := context.WithTimeout(context.Background(), cfg.ShutdownGrace)
	defer cancelGrace()
	select {
	case <-waitDone:
		logger.Info("all in-flight worker batches completed")
	case <-graceCtx.Done():
		cancelBatches()
		logger.Warn("shutdown grace expired; cancelling in-flight batches",
			"grace", cfg.ShutdownGrace.String())
	}

	stopHealth()
	var healthErr error
	if err := <-healthDone; err != nil {
		logger.Error("worker health server shutdown failed", "error", err)
		healthErr = err
	}

	cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), cfg.ShutdownGrace)
	defer cancelCleanup()
	return errors.Join(healthErr, runCleanup(cleanupCtx, logger))
}

// processBatch is a placeholder until P2-04 wires Processor.ProcessOne.
func processBatch(_ context.Context, logger *slog.Logger) {
	// TODO(Stage 3/5): Pull inbox_events, run the orchestration pipeline, and
	// submit the engine command through SDKGateway.
	logger.Debug("worker poll tick (no-op until Stage 3/5 inbox & engine wiring)")
}

// runCleanup releases resources in reverse creation order. Hooks are declared
// in creation order because server.RunCleanup reverses them.
func runCleanup(ctx context.Context, logger *slog.Logger) error {
	cleanup := []server.CleanupFunc{
		func(context.Context) error {
			logger.Info("worker cleanup: logger flushed")
			return nil
		},
		func(context.Context) error {
			// TODO(P2-04): close the IntegrationDB pool.
			logger.Debug("worker cleanup: IntegrationDB pool")
			return nil
		},
		func(context.Context) error {
			// TODO(P2-04): close the EngineDB pool.
			logger.Debug("worker cleanup: EngineDB pool")
			return nil
		},
		func(context.Context) error {
			// TODO(P2-04): close SDKGateway / sdk.Engine if they expose Close.
			logger.Debug("worker cleanup: SDKGateway / sdk.Engine")
			return nil
		},
	}
	return server.RunCleanup(ctx, logger, cleanup...)
}
