package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_engine/pkg/sdk"
	enginepostgres "github.com/osmai4603-collab/accountant_engine/storage/postgres"
	"github.com/osmai4603-collab/accountant_integration/internal/config"
	"github.com/osmai4603-collab/accountant_integration/internal/derivation"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/gateway"
	"github.com/osmai4603-collab/accountant_integration/internal/identity"
	"github.com/osmai4603-collab/accountant_integration/internal/mapping"
	"github.com/osmai4603-collab/accountant_integration/internal/normalization"
	"github.com/osmai4603-collab/accountant_integration/internal/orchestration"
	postgresstore "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres"
	"github.com/osmai4603-collab/accountant_integration/internal/reliability"
	"github.com/osmai4603-collab/accountant_integration/internal/routing"
	"github.com/osmai4603-collab/accountant_integration/internal/rules"
	"github.com/osmai4603-collab/accountant_integration/internal/server"
	"github.com/osmai4603-collab/accountant_integration/internal/validation"
)

type workerRuntime struct {
	processor       *orchestration.Processor
	outbox          *reliability.OutboxRelay
	integrationPool *pgxpool.Pool
	readinessCheck  func(context.Context) error
	cleanup         []server.CleanupFunc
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
	retryBudget, err := reliability.NewRetryBudget(cfg.RetryBudgetLimit, cfg.RetryBudgetWindow)
	if err != nil {
		return fail(err)
	}
	circuitBreaker, err := reliability.NewCircuitBreaker(cfg.CircuitBreakerThreshold, cfg.CircuitBreakerCooldown)
	if err != nil {
		return fail(err)
	}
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
			orchestration.UFISProcessorOptions{EngineTimeout: 30 * time.Second,
				RetryBudget: retryBudget, CircuitBreaker: circuitBreaker})
		if err != nil {
			return fail(err)
		}
		logger.Info("UFIS processing enabled", "event_type_count", len(cfg.UFISEventTypes))
	}
	processor, err := orchestration.NewProcessor(
		lifecycleStore, normalization.NewDefaultRegistry(), validation.NewValidator(),
		resolver, routing.NewSelector(), mapper, engineGateway,
		orchestration.ProcessorOptions{WorkerID: workerID, LeaseDuration: 2 * time.Minute, EngineTimeout: 30 * time.Second,
			RetryBudget: retryBudget, CircuitBreaker: circuitBreaker,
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
	return &workerRuntime{
		processor: processor, outbox: outboxRelay, integrationPool: integrationPool,
		readinessCheck: readinessCheck, cleanup: cleanup,
	}, nil
}

func workerInstanceID() string {
	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "worker"
	}
	return fmt.Sprintf("%s-%d", host, os.Getpid())
}
