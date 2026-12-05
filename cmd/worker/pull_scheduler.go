package main

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_integration/internal/config"
	"github.com/osmai4603-collab/accountant_integration/internal/connectors"
)

type connectorPullJob struct {
	source   string
	runner   *connectors.PullRunner
	systemID uuid.UUID
	leases   connectors.PullLeaseStore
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
