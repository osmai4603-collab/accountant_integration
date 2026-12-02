package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/osmai4603-collab/accountant_integration/internal/config"
	"github.com/osmai4603-collab/accountant_integration/internal/observability"
)

func main() {
	cfg, err := config.Load("accountant-integration-worker")
	if err != nil {
		panic(err)
	}
	logger := observability.NewLogger(cfg.ServiceName, cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Info("starting integration worker",
		"env", cfg.AppEnv,
		"poll_interval", cfg.WorkerPollWait.String(),
		"batch_size", cfg.WorkerBatch,
	)

	// TODO(Stage 5): Initialize Integration PostgreSQL pool, accountant_engine
	// storage/postgres adapter, sdk.NewBuilder(...).Build(ctx), and EngineGateway.
	ticker := time.NewTicker(cfg.WorkerPollWait)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			logger.Info("shutting down integration worker")
			return
		case <-ticker.C:
			logger.Debug("worker poll tick (no-op until Stage 3/5 inbox & engine wiring)")
		}
	}
}
