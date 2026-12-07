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
	"github.com/osmai4603-collab/accountant_integration/internal/config"
	"github.com/osmai4603-collab/accountant_integration/internal/derivation"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/gateway"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
	"github.com/osmai4603-collab/accountant_integration/internal/identity"
	"github.com/osmai4603-collab/accountant_integration/internal/mapping"
	"github.com/osmai4603-collab/accountant_integration/internal/normalization"
	"github.com/osmai4603-collab/accountant_integration/internal/orchestration"
	"github.com/osmai4603-collab/accountant_integration/internal/outboxhttp"
	ingestionpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/ingestion"
	orchestrationpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/orchestration"
	schemapostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/schema"
	"github.com/osmai4603-collab/accountant_integration/internal/reliability"
	"github.com/osmai4603-collab/accountant_integration/internal/routing"
	"github.com/osmai4603-collab/accountant_integration/internal/rules"
	"github.com/osmai4603-collab/accountant_integration/internal/sectors"
	"github.com/osmai4603-collab/accountant_integration/internal/server"
	"github.com/osmai4603-collab/accountant_integration/internal/validation"
)

type workerRuntime struct {
	processor          *orchestration.Processor
	outbox             *reliability.OutboxRelay
	integrationPool    *pgxpool.Pool
	engineStatusReader port.EngineStatusReader
	readinessCheck     func(context.Context) error
	cleanup            []server.CleanupFunc
}

func initWorkerRuntime(ctx context.Context, cfg config.Config, logger *slog.Logger) (*workerRuntime, error) {
	if strings.TrimSpace(cfg.IntegrationDSN) == "" || strings.TrimSpace(cfg.EngineDSN) == "" {
		return nil, errors.New("worker requires INTEGRATION_DB_DSN and ENGINE_DB_DSN")
	}
	sectorModules, err := sectors.NewDefaultModuleRegistry()
	if err != nil {
		return nil, errors.Join(errors.New("worker could not initialize sector modules"), err)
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
	if err := schemapostgres.CheckIntegrationSchema(ctx, integrationPool); err != nil {
		return fail(errors.New("worker integration schema is unavailable; apply the documented migrations"))
	}

	// The gateway owns engine storage, the SDK engine, and their teardown order.
	engineRuntime, err := gateway.OpenRuntime(ctx, cfg.EngineDSN)
	if err != nil {
		return fail(err)
	}
	cleanup = append(cleanup, engineRuntime.Close)

	lifecycleStore, err := ingestionpostgres.NewLifecycleStore(integrationPool)
	if err != nil {
		return fail(err)
	}
	identityMappingStore, err := orchestrationpostgres.NewIdentityMappingStore(integrationPool)
	if err != nil {
		return fail(err)
	}
	resolver, err := identity.NewResolver(identityMappingStore)
	if err != nil {
		return fail(err)
	}
	mapper, err := mapping.NewService(identityMappingStore, cfg.WorkerActorID)
	if err != nil {
		return fail(err)
	}
	fxStore, err := orchestrationpostgres.NewFXRateStore(integrationPool)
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
	var ufisProcessor orchestration.UFISHandler
	if len(cfg.UFISEventTypes) > 0 {
		planStore, storeErr := orchestrationpostgres.NewDerivationPlanStore(integrationPool)
		if storeErr != nil {
			return fail(storeErr)
		}
		planner, planErr := derivation.NewPlanner(planStore)
		if planErr != nil {
			return fail(planErr)
		}
		derivationStore, storeErr := orchestrationpostgres.NewDerivationStore(integrationPool)
		if storeErr != nil {
			return fail(storeErr)
		}
		rulesStore, storeErr := orchestrationpostgres.NewRulesStore(integrationPool)
		if storeErr != nil {
			return fail(storeErr)
		}
		evaluator, evalErr := rules.NewEvaluator(rulesStore)
		if evalErr != nil {
			return fail(evalErr)
		}
		postingStore, storeErr := orchestrationpostgres.NewPostingSetStore(integrationPool)
		if storeErr != nil {
			return fail(storeErr)
		}
		ufisProcessor, err = orchestration.NewUFISProcessor(lifecycleStore, normalization.NewRegistryFromModules(sectorModules), validation.NewValidatorFromModules(sectorModules),
			resolver, routing.NewSelectorFromModules(sectorModules), planner, derivation.NewService(), derivationStore, evaluator,
			rulesStore, mapper, postingStore, engineRuntime, engineRuntime,
			orchestration.UFISProcessorOptions{EngineTimeout: 30 * time.Second,
				RetryBudget: retryBudget, CircuitBreaker: circuitBreaker})
		if err != nil {
			return fail(err)
		}
		logger.Info("UFIS processing enabled", "event_type_count", len(cfg.UFISEventTypes))
	}
	processor, err := orchestration.NewProcessor(
		lifecycleStore, normalization.NewRegistryFromModules(sectorModules), validation.NewValidatorFromModules(sectorModules),
		resolver, routing.NewSelectorFromModules(sectorModules), mapper, engineRuntime,
		orchestration.ProcessorOptions{WorkerID: workerID, LeaseDuration: 2 * time.Minute, EngineTimeout: 30 * time.Second,
			RetryBudget: retryBudget, CircuitBreaker: circuitBreaker,
			UFISProcessor: ufisProcessor, UFISEventTypes: cfg.UFISEventTypes},
	)
	if err != nil {
		return fail(err)
	}
	var outboxRelay *reliability.OutboxRelay
	if cfg.OutboxHMACSecret != "" {
		outboxStore, storeErr := ingestionpostgres.NewOutboxStore(integrationPool)
		if storeErr != nil {
			return fail(storeErr)
		}
		publisher, publisherErr := outboxhttp.NewSigningPublisherWithPolicy(
			[]byte(cfg.OutboxHMACSecret),
			10*time.Second,
			outboxhttp.SigningPublisherPolicy{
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
		return errors.Join(integrationPool.Ping(checkCtx), schemapostgres.CheckIntegrationSchema(checkCtx, integrationPool), engineRuntime.HealthCheck(checkCtx))
	}
	return &workerRuntime{
		processor: processor, outbox: outboxRelay, integrationPool: integrationPool,
		engineStatusReader: engineRuntime, readinessCheck: readinessCheck, cleanup: cleanup,
	}, nil
}

func workerInstanceID() string {
	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "worker"
	}
	return fmt.Sprintf("%s-%d", host, os.Getpid())
}
