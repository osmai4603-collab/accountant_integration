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
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/config"
	"github.com/osmai4603-collab/accountant_integration/internal/derivation"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/gateway"
	"github.com/osmai4603-collab/accountant_integration/internal/identity"
	"github.com/osmai4603-collab/accountant_integration/internal/mapping"
	"github.com/osmai4603-collab/accountant_integration/internal/normalization"
	"github.com/osmai4603-collab/accountant_integration/internal/observability"
	"github.com/osmai4603-collab/accountant_integration/internal/orchestration"
	postgresstore "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres"
	"github.com/osmai4603-collab/accountant_integration/internal/reliability"
	"github.com/osmai4603-collab/accountant_integration/internal/routing"
	"github.com/osmai4603-collab/accountant_integration/internal/rules"
	"github.com/osmai4603-collab/accountant_integration/internal/server"
	"github.com/osmai4603-collab/accountant_integration/internal/validation"
	"github.com/osmai4603-collab/accounting_engine/pkg/sdk"
	enginepostgres "github.com/osmai4603-collab/accounting_engine/storage/postgres"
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
	runtime, err := initWorkerRuntime(ctx, cfg, logger)
	if err != nil {
		return err
	}

	logger.Info("starting integration worker",
		"env", cfg.AppEnv,
		"poll_interval", cfg.WorkerPollWait.String(),
		"batch_size", cfg.WorkerBatch,
	)

	// Optional lightweight health server for Kubernetes deployments. A bind
	// failure only disables probes; it must not stop event processing.
	health := server.NewHealthRegistry(cfg.ServiceName, runtime.readinessCheck)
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

	// At most one batch runs at a time. This keeps the poll loop responsive
	// without accumulating goroutines when processing is slower than the poll
	// interval.
	batchSlot := make(chan struct{}, 1)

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
		case <-ticker.C:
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
					processBatch(batchCtx, logger, runtime.processor, runtime.outbox, cfg.WorkerBatch)
				}()
			default:
				logger.Debug("previous worker batch still running; skipping poll tick")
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

	cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), cfg.ShutdownGrace)
	defer cancelCleanup()
	return errors.Join(healthErr, runCleanup(cleanupCtx, logger, runtime.cleanup...))
}

func processBatch(ctx context.Context, logger *slog.Logger, processor *orchestration.Processor, outbox *reliability.OutboxRelay, batchSize int) {
	processed := 0
	for processed < batchSize {
		if ctx.Err() != nil {
			logger.Debug("skipping remaining worker batch; context cancelled")
			return
		}
		worked, err := processor.ProcessOne(ctx)
		if err != nil {
			logger.Error("worker event processing stopped", "error_type", fmt.Sprintf("%T", err))
			return
		}
		if !worked {
			break
		}
		processed++
	}
	if processed > 0 {
		logger.Debug("worker batch completed", "processed_count", processed)
	}
	if outbox != nil && ctx.Err() == nil {
		if _, err := outbox.ProcessOne(ctx); err != nil {
			logger.Warn("outbox delivery attempt failed; retry was scheduled", "error_type", fmt.Sprintf("%T", err))
		}
	}
}

type workerRuntime struct {
	processor      *orchestration.Processor
	outbox         *reliability.OutboxRelay
	readinessCheck func(context.Context) error
	cleanup        []server.CleanupFunc
}

func initWorkerRuntime(ctx context.Context, cfg config.Config, logger *slog.Logger) (*workerRuntime, error) {
	if strings.TrimSpace(cfg.IntegrationDSN) == "" || strings.TrimSpace(cfg.EngineDSN) == "" {
		return nil, errors.New("worker requires INTEGRATION_DB_DSN and ENGINE_DB_DSN")
	}
	cleanup := []server.CleanupFunc{
		func(context.Context) error {
			logger.Info("worker cleanup complete")
			return nil
		},
	}
	fail := func(cause error) (*workerRuntime, error) {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownGrace)
		defer cancel()
		return nil, errors.Join(cause, server.RunCleanup(cleanupCtx, logger, cleanup...))
	}

	integrationPool, err := pgxpool.New(ctx, cfg.IntegrationDSN)
	if err != nil {
		return fail(errors.New("worker could not initialize the integration database pool"))
	}
	cleanup = append(cleanup, func(context.Context) error { integrationPool.Close(); return nil })
	if err := integrationPool.Ping(ctx); err != nil {
		return fail(errors.New("worker could not connect to the integration database"))
	}
	if err := postgresstore.CheckIntegrationSchema(ctx, integrationPool); err != nil {
		return fail(errors.New("worker integration schema is unavailable; apply the documented migrations"))
	}

	engineStorage, err := enginepostgres.New(ctx, cfg.EngineDSN)
	if err != nil {
		return fail(errors.New("worker could not initialize accountant_engine PostgreSQL storage"))
	}
	cleanup = append(cleanup, func(context.Context) error { engineStorage.Close(); return nil })
	engine, err := sdk.NewBuilder(sdk.WithStoragePorts(engineStorage.Ports())).Build(ctx)
	if err != nil {
		return fail(errors.New("worker could not build accountant_engine SDK"))
	}
	cleanup = append(cleanup, func(cleanupCtx context.Context) error { return engine.CloseWithContext(cleanupCtx) })

	engineGateway, err := gateway.NewSDKGateway(engine, engineStorage.Driver(), engineStorage)
	if err != nil {
		return fail(errors.New("worker could not initialize SDKGateway"))
	}
	lifecycleStore, err := postgresstore.NewLifecycleStore(integrationPool)
	if err != nil {
		return fail(err)
	}
	identityMappingStore, err := postgresstore.NewIdentityMappingStore(integrationPool)
	if err != nil {
		return fail(err)
	}
	resolver, err := identity.NewResolver(identityMappingStore)
	if err != nil {
		return fail(err)
	}
	mapper, err := mapping.NewService(identityMappingStore, os.Getenv("WORKER_ACTOR_ID"))
	if err != nil {
		return fail(err)
	}
	fxStore, err := postgresstore.NewFXRateStore(integrationPool)
	if err != nil {
		return fail(err)
	}
	if err := mapper.SetExchangeRateProvider(mapping.NewStoredFXRateProvider(fxStore)); err != nil {
		return fail(err)
	}
	workerID := workerInstanceID()
	var ufisProcessor *orchestration.UFISProcessor
	if len(cfg.UFISEventTypes) > 0 {
		planStore, storeErr := postgresstore.NewDerivationPlanStore(integrationPool)
		if storeErr != nil {
			return fail(storeErr)
		}
		planner, planErr := derivation.NewPlanner(planStore)
		if planErr != nil {
			return fail(planErr)
		}
		derivationStore, storeErr := postgresstore.NewDerivationStore(integrationPool)
		if storeErr != nil {
			return fail(storeErr)
		}
		rulesStore, storeErr := postgresstore.NewRulesStore(integrationPool)
		if storeErr != nil {
			return fail(storeErr)
		}
		evaluator, evalErr := rules.NewEvaluator(rulesStore)
		if evalErr != nil {
			return fail(evalErr)
		}
		postingStore, storeErr := postgresstore.NewPostingSetStore(integrationPool)
		if storeErr != nil {
			return fail(storeErr)
		}
		ufisProcessor, err = orchestration.NewUFISProcessor(lifecycleStore, normalization.NewDefaultRegistry(), validation.NewValidator(),
			resolver, routing.NewSelector(), planner, derivation.NewService(), derivationStore, evaluator,
			rulesStore, mapper, postingStore, engineGateway, engineGateway,
			orchestration.UFISProcessorOptions{EngineTimeout: 30 * time.Second})
		if err != nil {
			return fail(err)
		}
		logger.Info("UFIS processing enabled", "event_type_count", len(cfg.UFISEventTypes))
	}
	processor, err := orchestration.NewProcessor(
		lifecycleStore, normalization.NewDefaultRegistry(), validation.NewValidator(),
		resolver, routing.NewSelector(), mapper, engineGateway,
		orchestration.ProcessorOptions{WorkerID: workerID, LeaseDuration: 2 * time.Minute, EngineTimeout: 30 * time.Second,
			UFISProcessor: ufisProcessor, UFISEventTypes: cfg.UFISEventTypes},
	)
	if err != nil {
		return fail(err)
	}
	var outboxRelay *reliability.OutboxRelay
	if cfg.OutboxHMACSecret != "" {
		outboxStore, storeErr := postgresstore.NewOutboxStore(integrationPool)
		if storeErr != nil {
			return fail(storeErr)
		}
		publisher, publisherErr := reliability.NewSigningPublisherWithPolicy(
			[]byte(cfg.OutboxHMACSecret),
			10*time.Second,
			reliability.SigningPublisherPolicy{
				RequireHTTPS: cfg.OutboxRequireHTTPS,
				AllowedHosts: cfg.OutboxAllowedHosts,
			},
		)
		if publisherErr != nil {
			return fail(publisherErr)
		}
		outboxRelay, err = reliability.NewOutboxRelay(outboxStore, publisher, publisher,
			reliability.DefaultRetryPolicy(), workerID, 30*time.Second)
		if err != nil {
			return fail(err)
		}
	} else {
		logger.Warn("outbox relay is disabled; set OUTBOX_HMAC_SECRET to deliver configured notifications")
	}
	readinessCheck := func(checkCtx context.Context) error {
		return errors.Join(integrationPool.Ping(checkCtx), postgresstore.CheckIntegrationSchema(checkCtx, integrationPool), engineGateway.HealthCheck(checkCtx))
	}
	return &workerRuntime{processor: processor, outbox: outboxRelay, readinessCheck: readinessCheck, cleanup: cleanup}, nil
}

func workerInstanceID() string {
	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "worker"
	}
	return fmt.Sprintf("%s-%d", host, os.Getpid())
}

// runCleanup releases resources in reverse creation order.
func runCleanup(ctx context.Context, logger *slog.Logger, cleanup ...server.CleanupFunc) error {
	return server.RunCleanup(ctx, logger, cleanup...)
}
