package gateway

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/osmai4603-collab/accountant_engine/pkg/sdk"
	enginepostgres "github.com/osmai4603-collab/accountant_engine/storage/postgres"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
)

// Runtime owns the in-process accountant_engine resources. It creates and
// closes the engine PostgreSQL adapter and the SDK engine so production
// entrypoints never import or manage engine storage directly.
type Runtime struct {
	*SDKGateway
	engine  sdk.Engine
	storage *enginepostgres.Adapter
}

var (
	_ port.EngineGateway   = (*Runtime)(nil)
	_ port.ReversalGateway = (*Runtime)(nil)
)

// OpenRuntime initializes the engine storage adapter, builds the SDK engine,
// and exposes the result through the gateway ports. If any step fails, all
// resources created up to that point are released before returning.
//
// The caller owns the returned runtime and must call Close during shutdown.
// The engine is closed before its storage adapter, matching the original
// worker teardown order.
func OpenRuntime(ctx context.Context, dsn string) (*Runtime, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, errors.New("gateway: engine DSN is required for runtime initialization")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	storage, err := enginepostgres.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("gateway: initialize accountant_engine PostgreSQL storage: %w", err)
	}
	engine, err := sdk.NewBuilder(sdk.WithStoragePorts(storage.Ports())).Build(ctx)
	if err != nil {
		storage.Close()
		return nil, fmt.Errorf("gateway: build accountant_engine SDK: %w", err)
	}
	sdkGateway, err := NewSDKGateway(engine, storage.Driver(), storage)
	if err != nil {
		closeErr := engine.CloseWithContext(ctx)
		storage.Close()
		return nil, errors.Join(err, closeErr)
	}
	return &Runtime{SDKGateway: sdkGateway, engine: engine, storage: storage}, nil
}

// NewRuntime is an alias for OpenRuntime.
func NewRuntime(ctx context.Context, dsn string) (*Runtime, error) {
	return OpenRuntime(ctx, dsn)
}

// Close releases the engine and its storage adapter in teardown order. It is
// safe to call on a nil runtime.
func (r *Runtime) Close(ctx context.Context) error {
	if r == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var errs []error
	if r.engine != nil {
		if err := r.engine.CloseWithContext(ctx); err != nil {
			errs = append(errs, fmt.Errorf("gateway: close accountant_engine SDK: %w", err))
		}
	}
	if r.storage != nil {
		r.storage.Close()
	}
	return errors.Join(errs...)
}
