package main

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/osmai4603-collab/accountant_integration/internal/orchestration"
	"github.com/osmai4603-collab/accountant_integration/internal/reliability"
)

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
