package gateway

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	enginepostgres "github.com/osmai4603-collab/accountant_engine/storage/postgres"
)

// EngineStatusSource owns the engine PostgreSQL connection used by the
// Control Plane to read Idempotency state. Constructing it here keeps the
// accountant_engine storage dependency inside the gateway Anti-Corruption
// Layer so callers such as cmd/admin are not coupled to the engine schema.
type EngineStatusSource struct {
	pool    *pgxpool.Pool
	storage *enginepostgres.Adapter
	reader  *StatusReader
}

// OpenEngineStatusSource initializes the engine database pool and exposes the
// read-only idempotency status port. The context is used only for pool
// initialization; callers should call Ping to verify connectivity.
func OpenEngineStatusSource(ctx context.Context, dsn string) (*EngineStatusSource, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, errors.New("gateway: engine DSN is required for status lookup")
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, errors.New("gateway: could not initialize the engine database pool")
	}
	storage := enginepostgres.NewWithPool(pool)
	reader, err := NewStatusReader(storage.Ports().Events.Idempotency)
	if err != nil {
		pool.Close()
		return nil, err
	}
	return &EngineStatusSource{pool: pool, storage: storage, reader: reader}, nil
}

// StatusReader returns the engine status port consumed by reliability.ReplayService.
func (s *EngineStatusSource) StatusReader() *StatusReader {
	if s == nil {
		return nil
	}
	return s.reader
}

// Ping verifies engine storage readiness.
func (s *EngineStatusSource) Ping(ctx context.Context) error {
	if s == nil || s.storage == nil {
		return errors.New("gateway: engine status source is not configured")
	}
	return s.storage.Ping(ctx)
}

// Close releases the engine connection pool.
func (s *EngineStatusSource) Close() {
	if s == nil || s.pool == nil {
		return
	}
	s.pool.Close()
}
