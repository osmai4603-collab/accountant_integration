package main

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
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_engine/pkg/sdk"
	enginepostgres "github.com/osmai4603-collab/accountant_engine/storage/postgres"
	"github.com/osmai4603-collab/accountant_integration/internal/config"
	"github.com/osmai4603-collab/accountant_integration/internal/connectors"
	"github.com/osmai4603-collab/accountant_integration/internal/derivation"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/gateway"
	"github.com/osmai4603-collab/accountant_integration/internal/identity"
	"github.com/osmai4603-collab/accountant_integration/internal/ingestion"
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
	metricsStore, err := postgresstore.NewOperationalMetricsStore(runtime.integrationPool)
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
	if cfg.ConnectorPullInterval > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			runConnectorPullSchedule(ctx, cfg, runtime.integrationPool, logger)
		}()
		logger.Info("connector pull scheduler enabled",
			"interval", cfg.ConnectorPullInterval.String())
	}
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

type outboxBatchProcessor interface {
	ProcessOne(context.Context) (bool, error)
}

func processOutboxBatch(ctx context.Context, logger *slog.Logger, outbox outboxBatchProcessor, batchSize int) int {
	delivered := 0
	for deliveredAttempts := 0; outbox != nil && deliveredAttempts < batchSize; deliveredAttempts++ {
		if ctx.Err() != nil {
			logger.Debug("stopping outbox batch; context cancelled")
			break
		}

		worked, err := outbox.ProcessOne(ctx)
		if ctx.Err() != nil {
			break
		}
		if err != nil {
			logger.Warn("outbox delivery attempt failed; retry was scheduled", "error_type", fmt.Sprintf("%T", err))
			if !worked {
				break
			}
			continue
		}
		if !worked {
			break
		}
		delivered++
	}
	if delivered > 0 {
		logger.Debug("outbox batch completed", "delivered_count", delivered)
	}
	return delivered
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
	if outbox != nil {
		processOutboxBatch(ctx, logger, outbox, batchSize)
	}
}

type workerRuntime struct {
	processor       *orchestration.Processor
	outbox          *reliability.OutboxRelay
	integrationPool *pgxpool.Pool
	readinessCheck  func(context.Context) error
	cleanup         []server.CleanupFunc
}

type connectorPullJob struct {
	source   string
	runner   *connectors.PullRunner
	systemID uuid.UUID
	leases   connectors.PullLeaseStore
}

type connectorRuntimeSettings struct {
	BaseURL      string   `json:"base_url"`
	CheckURL     string   `json:"check_url"`
	AllowedHosts []string `json:"allowed_hosts"`
	CursorParam  string   `json:"cursor_param"`
	RequireHTTPS bool     `json:"require_https"`
	PageLimit    int      `json:"page_limit"`
	Retries      int      `json:"retries"`
	OAuth        *struct {
		TokenURL               string   `json:"token_url"`
		AllowedHosts           []string `json:"allowed_hosts"`
		ClientID               string   `json:"client_id"`
		ClientSecretRef        string   `json:"client_secret_ref"`
		InitialRefreshTokenRef string   `json:"initial_refresh_token_ref"`
		Scope                  string   `json:"scope"`
		Grant                  string   `json:"grant"`
	} `json:"oauth,omitempty"`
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

func buildConnectorPullJobs(ctx context.Context, cfg config.Config, pool *pgxpool.Pool) ([]connectorPullJob, error) {
	active, err := postgresstore.ListActivePullConfigs(ctx, pool)
	if err != nil {
		return nil, err
	}
	if len(active) == 0 {
		return nil, nil
	}
	inboxStore, err := postgresstore.NewInboxStore(pool)
	if err != nil {
		return nil, err
	}
	inbound, err := ingestion.NewService(inboxStore)
	if err != nil {
		return nil, err
	}
	checkpoints, err := postgresstore.NewConnectorCheckpointStore(pool)
	if err != nil {
		return nil, err
	}
	leases, err := postgresstore.NewConnectorPullLeaseStore(pool)
	if err != nil {
		return nil, err
	}
	return buildConnectorPullJobsFromActive(
		ctx,
		cfg,
		active,
		checkpoints,
		ingestion.ConnectorAcceptor(inbound),
		leases,
		postgresstore.EnvSecretRefResolver{},
		func(cipher connectors.TokenCipher) (connectors.OAuthTokenStore, error) {
			return postgresstore.NewPostgresOAuthTokenStore(pool, cipher)
		},
	), nil
}

func buildConnectorPullJobsFromActive(
	ctx context.Context,
	cfg config.Config,
	active []postgresstore.ActivePullConfig,
	checkpoints connectors.CheckpointStore,
	acceptor connectors.AcceptFunc,
	leases connectors.PullLeaseStore,
	secretResolver postgresstore.SecretRefResolver,
	newTokenStore func(connectors.TokenCipher) (connectors.OAuthTokenStore, error),
) []connectorPullJob {
	jobs := make([]connectorPullJob, 0, len(active))
	for _, registered := range active {
		var settings connectorRuntimeSettings
		decoder := json.NewDecoder(strings.NewReader(string(registered.Settings)))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&settings); err != nil {
			slog.Warn("worker skipped connector with invalid REST settings",
				"source_system", registered.System.SourceSystem, "error_type", fmt.Sprintf("%T", err))
			continue
		}
		if !settings.RequireHTTPS || len(settings.AllowedHosts) == 0 {
			slog.Warn("worker skipped insecure connector configuration",
				"source_system", registered.System.SourceSystem)
			continue
		}
		restConfig := connectors.RESTPullConfig{
			BaseURL: settings.BaseURL, CheckURL: settings.CheckURL, AllowedHosts: settings.AllowedHosts,
			CursorParam: settings.CursorParam, RequireHTTPS: true, PageLimit: settings.PageLimit,
			Retries: settings.Retries,
			Mapper: func(raw json.RawMessage) (connectors.InboundRecord, error) {
				var event struct {
					TenantID       string `json:"tenant_id"`
					CompanyID      string `json:"company_id"`
					LedgerID       string `json:"ledger_id"`
					SourceEventID  string `json:"source_event_id"`
					IdempotencyKey string `json:"idempotency_key"`
				}
				if err := json.Unmarshal(raw, &event); err != nil {
					return connectors.InboundRecord{}, errors.New("REST record is not a valid JSON event")
				}
				if event.TenantID != registered.System.TenantID || event.CompanyID != registered.System.CompanyID.String() {
					return connectors.InboundRecord{}, errors.New("REST record does not match the registered tenant and company")
				}
				ledgerID := strings.TrimSpace(event.LedgerID)
				if ledgerID == "" {
					if len(registered.System.AllowedLedgerIDs) != 1 {
						return connectors.InboundRecord{}, errors.New("REST record must identify one of the registered allowed ledgers")
					}
					ledgerID = registered.System.AllowedLedgerIDs[0]
				}
				allowedLedger := false
				for _, allowed := range registered.System.AllowedLedgerIDs {
					if ledgerID == allowed {
						allowedLedger = true
						break
					}
				}
				if !allowedLedger {
					return connectors.InboundRecord{}, errors.New("REST record ledger is not allowed for the connected system")
				}
				key := strings.TrimSpace(event.IdempotencyKey)
				if key == "" {
					key = strings.TrimSpace(event.SourceEventID)
				}
				if key == "" {
					return connectors.InboundRecord{}, errors.New("REST record requires idempotency_key or source_event_id")
				}
				body, err := applyLedgerID(raw, ledgerID)
				if err != nil {
					return connectors.InboundRecord{}, err
				}
				return connectors.InboundRecord{
					Message: connectors.RawInboundMessage{
						SourceSystem: registered.System.SourceSystem,
						Body:         body,
						ReceivedAt:   time.Now().UTC(),
					},
					IdempotencyKey: key,
				}, nil
			},
		}
		if settings.OAuth != nil {
			if len(cfg.ConnectorTokenEncryptionKey) != 32 {
				slog.Warn("worker skipped OAuth connector with missing token encryption key",
					"source_system", registered.System.SourceSystem)
				continue
			}
			clientSecret, err := secretResolver.Resolve(ctx, settings.OAuth.ClientSecretRef)
			if err != nil {
				slog.Warn("worker skipped OAuth connector with unavailable client secret",
					"source_system", registered.System.SourceSystem, "error_type", fmt.Sprintf("%T", err))
				continue
			}
			initialRefresh := ""
			if settings.OAuth.InitialRefreshTokenRef != "" {
				refresh, err := secretResolver.Resolve(ctx, settings.OAuth.InitialRefreshTokenRef)
				if err != nil {
					slog.Warn("worker skipped OAuth connector with unavailable refresh token",
						"source_system", registered.System.SourceSystem, "error_type", fmt.Sprintf("%T", err))
					continue
				}
				initialRefresh = string(refresh)
			}
			tokenCipher, err := connectors.NewAESGCMTokenCipher(cfg.ConnectorTokenEncryptionKey)
			if err != nil {
				slog.Warn("worker skipped OAuth connector with invalid token cipher",
					"source_system", registered.System.SourceSystem, "error_type", fmt.Sprintf("%T", err))
				continue
			}
			tokenStore, err := newTokenStore(tokenCipher)
			if err != nil {
				slog.Warn("worker skipped OAuth connector with unavailable token store",
					"source_system", registered.System.SourceSystem, "error_type", fmt.Sprintf("%T", err))
				continue
			}
			tokenManager, err := connectors.NewOAuth2TokenManager(connectors.OAuth2Config{
				SystemID: registered.System.ID, TokenURL: settings.OAuth.TokenURL,
				AllowedHosts: settings.OAuth.AllowedHosts, ClientID: settings.OAuth.ClientID,
				ClientSecret: string(clientSecret), InitialRefreshToken: initialRefresh,
				Scope: settings.OAuth.Scope, Grant: connectors.OAuthGrant(settings.OAuth.Grant),
			}, tokenStore)
			if err != nil {
				slog.Warn("worker skipped OAuth connector with invalid config",
					"source_system", registered.System.SourceSystem, "error_type", fmt.Sprintf("%T", err))
				continue
			}
			restConfig.BearerToken = tokenManager.AccessToken
		}
		restConnector, err := connectors.NewRESTPullConnector(restConfig)
		if err != nil {
			slog.Warn("worker skipped invalid REST connector",
				"source_system", registered.System.SourceSystem, "error_type", fmt.Sprintf("%T", err))
			continue
		}
		runner, err := connectors.NewPullRunner(registered.System.ID, restConnector, checkpoints, acceptor)
		if err != nil {
			slog.Warn("worker skipped connector with unavailable pull runner",
				"source_system", registered.System.SourceSystem, "error_type", fmt.Sprintf("%T", err))
			continue
		}
		jobs = append(jobs, connectorPullJob{
			source: registered.System.SourceSystem, runner: runner,
			systemID: registered.System.ID, leases: leases,
		})
	}
	return jobs
}

func applyLedgerID(raw json.RawMessage, ledgerID string) ([]byte, error) {
	var event map[string]json.RawMessage
	if json.Unmarshal(raw, &event) != nil {
		return nil, errors.New("REST record must be a JSON object")
	}
	if event == nil {
		return nil, errors.New("REST record must be a JSON object")
	}
	encoded, err := json.Marshal(ledgerID)
	if err != nil {
		return nil, fmt.Errorf("encode REST ledger ID: %w", err)
	}
	event["ledger_id"] = encoded
	body, err := json.Marshal(event)
	if err != nil {
		return nil, fmt.Errorf("encode REST event: %w", err)
	}
	return body, nil
}

func runConnectorPullSchedule(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, logger *slog.Logger) {
	owner := workerInstanceID()
	leaseDuration := cfg.ConnectorPullInterval * 2
	if leaseDuration < 30*time.Second {
		leaseDuration = 30 * time.Second
	}
	runConnectorPullLoop(ctx, cfg.ConnectorPullInterval, owner, leaseDuration, logger, func(refreshCtx context.Context) ([]connectorPullJob, error) {
		return buildConnectorPullJobs(refreshCtx, cfg, pool)
	})
}

func runConnectorPullLoop(
	ctx context.Context,
	interval time.Duration,
	owner string,
	leaseDuration time.Duration,
	logger *slog.Logger,
	refresh func(context.Context) ([]connectorPullJob, error),
) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		jobs, err := refresh(ctx)
		if err != nil {
			logger.Error("connector pull configuration refresh failed", "error_type", fmt.Sprintf("%T", err))
			jobs = nil
		}
		for _, job := range jobs {
			if ctx.Err() != nil {
				return
			}
			syncConnectorPullJob(ctx, logger, job, owner, leaseDuration)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func syncConnectorPullJob(ctx context.Context, logger *slog.Logger, job connectorPullJob, owner string, leaseDuration time.Duration) {
	if job.runner == nil {
		logger.Error("connector pull skipped", "source_system", job.source, "error", "runner is not configured")
		return
	}
	if job.leases == nil || job.systemID == uuid.Nil {
		logger.Error("connector pull skipped", "source_system", job.source, "error", "pull lease store is not configured")
		return
	}
	claimed, err := job.leases.Claim(ctx, job.systemID, owner, leaseDuration)
	if err != nil {
		logger.Error("connector pull lease claim failed", "source_system", job.source, "error_type", fmt.Sprintf("%T", err))
		return
	}
	if !claimed {
		logger.Debug("connector pull skipped; lease held by another worker", "source_system", job.source)
		return
	}
	defer func() {
		releaseCtx, cancelRelease := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancelRelease()
		if err := job.leases.Release(releaseCtx, job.systemID, owner); err != nil {
			logger.Warn("connector pull lease release failed", "source_system", job.source, "error_type", fmt.Sprintf("%T", err))
		}
	}()
	count, err := job.runner.Sync(ctx)
	if err != nil {
		logger.Error("connector pull failed", "source_system", job.source, "error_type", fmt.Sprintf("%T", err))
		return
	}
	if count > 0 {
		logger.Info("connector pull accepted records", "source_system", job.source, "record_count", count)
	}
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
