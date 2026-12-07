package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/osmai4603-collab/accountant_integration/internal/config"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/statushttp"
	"github.com/osmai4603-collab/accountant_integration/internal/observability"
	reliabilitypostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/reliability"
	"github.com/osmai4603-collab/accountant_integration/internal/server"
)

func main() {
	if err := run(); err != nil {
		observability.NewLogger("accountant-integration-worker", "error").
			Error("Worker exited with error", "error", err)
		os.Exit(1)
	}
}

func bindWorkerHealthListener(cfg config.Config) (net.Listener, error) {
	if cfg.WorkerHealthAddr == "" {
		return nil, nil
	}
	listener, err := net.Listen("tcp", cfg.WorkerHealthAddr)
	if err != nil {
		return nil, err
	}
	return listener, nil
}

func run() error {
	cfg, err := config.Load("accountant-integration-worker")
	if err != nil {
		return err
	}
	logger := observability.NewLogger(cfg.ServiceName, cfg.LogLevel)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	runtime, err := initWorkerRuntime(ctx, cfg, logger)
	if err != nil {
		return err
	}
	return runWorkerRuntime(ctx, cfg, logger, runtime)
}

func runWorkerRuntime(ctx context.Context, cfg config.Config, logger *slog.Logger, runtime *workerRuntime) (runErr error) {
	defer func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), cfg.ShutdownGrace)
		defer cancelCleanup()
		runErr = errors.Join(runErr, runCleanup(cleanupCtx, logger, runtime.cleanup...))
	}()

	logger.Info("starting integration worker",
		"env", cfg.AppEnv,
		"poll_interval", cfg.WorkerPollWait.String(),
		"batch_size", cfg.WorkerBatch,
		"worker_concurrency", cfg.WorkerConcurrency,
	)

	// Optional lightweight health server for Kubernetes deployments. It also
	// exposes the authenticated internal engine-status endpoint consumed by
	// cmd/admin. A bind failure only disables probes and that endpoint; it must
	// not stop event processing.
	health := server.NewHealthRegistry(cfg.ServiceName, runtime.readinessCheck)
	healthMux := http.NewServeMux()
	health.Register(healthMux, "/livez", "/readyz", "/startupz")
	metricsStore, err := reliabilitypostgres.NewOperationalMetricsStore(runtime.integrationPool)
	if err != nil {
		return err
	}
	healthMux.Handle("GET /metrics", observability.MetricsHandler(metricsStore, func() observability.ReplicaSnapshot {
		state := runtime.processor.ReliabilitySnapshot()
		return observability.ReplicaSnapshot{
			CircuitBreakerState: state.CircuitBreakerState,
			RetryBudgetUsed:     state.RetryBudgetUsed,
			RetryBudgetLimit:    state.RetryBudgetLimit,
		}
	}))
	if cfg.EngineStatusToken != "" {
		statusHandler, statusErr := statushttp.NewHandler(runtime.engineStatusReader, cfg.EngineStatusToken)
		if statusErr != nil {
			return statusErr
		}
		healthMux.Handle("GET /internal/v1/engine/events/status", statusHandler)
	} else {
		logger.Warn("internal engine status endpoint disabled; set ENGINE_STATUS_AUTH_TOKEN to enable admin replay checks")
	}
	healthCfg := cfg
	healthCfg.DrainDelay = 0 // the worker registry drains explicitly below
	healthLifecycle := server.New(healthCfg, logger, healthMux, health)

	healthCtx, stopHealth := context.WithCancel(context.Background())
	defer stopHealth()
	healthDone := make(chan error, 1)
	switch cfg.WorkerHealthAddr {
	case "":
		logger.Info("worker health server disabled; set WORKER_HEALTH_ADDR to enable probes")
		healthDone <- nil
	default:
		listener, listenErr := bindWorkerHealthListener(cfg)
		if listenErr != nil {
			if cfg.EngineStatusToken != "" {
				return fmt.Errorf("worker required health server failed to bind %s: %w", cfg.WorkerHealthAddr, listenErr)
			}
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
	if cfg.ConnectorPullInterval > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			runConnectorPullSchedule(ctx, cfg, runtime.integrationPool, logger)
		}()
		logger.Info("connector pull scheduler enabled",
			"interval", cfg.ConnectorPullInterval.String())
	}
	inboxTicker := time.NewTicker(cfg.WorkerPollWait)
	defer inboxTicker.Stop()
	outboxTicker := time.NewTicker(cfg.WorkerPollWait)
	defer outboxTicker.Stop()

	// Batches are detached from the signal context so SIGTERM does not abort
	// work that is already in flight. They are cancelled only if the shutdown
	// grace period expires.
	batchCtx, cancelBatches := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelBatches()

	// Inbox batches use bounded concurrency. Outbox delivery has an independent
	// slot and ticker so slow inbox work cannot block message delivery.
	batchSlot := make(chan struct{}, cfg.WorkerConcurrency)
	outboxSlot := make(chan struct{}, 1)

runLoop:
	for {
		// Give termination priority over a ready tick so no new batch is
		// pulled after the signal has been observed.
		if ctx.Err() != nil {
			logger.Info("shutdown signal received; stopping new worker batches")
			break runLoop
		}

		select {
		case <-ctx.Done():
			logger.Info("shutdown signal received; stopping new worker batches")
			break runLoop
		case <-inboxTicker.C:
			if ctx.Err() != nil {
				logger.Info("shutdown signal received; stopping new worker batches")
				break runLoop
			}
			select {
			case batchSlot <- struct{}{}:
				wg.Add(1)
				go func() {
					defer wg.Done()
					defer func() { <-batchSlot }()
					processInboxBatch(batchCtx, logger, runtime.processor, cfg.WorkerBatch)
				}()
			default:
				logger.Debug("worker concurrency exhausted; skipping inbox poll tick")
			}
		case <-outboxTicker.C:
			if ctx.Err() != nil {
				break runLoop
			}
			if runtime.outbox == nil {
				continue
			}
			select {
			case outboxSlot <- struct{}{}:
				wg.Add(1)
				go func() {
					defer wg.Done()
					defer func() { <-outboxSlot }()
					processOutboxBatch(batchCtx, logger, runtime.outbox, cfg.WorkerBatch)
				}()
			default:
				logger.Debug("outbox batch still running; skipping outbox poll tick")
			}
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
	return healthErr
}

// runCleanup releases resources in reverse creation order.
func runCleanup(ctx context.Context, logger *slog.Logger, cleanup ...server.CleanupFunc) error {
	return server.RunCleanup(ctx, logger, cleanup...)
}
