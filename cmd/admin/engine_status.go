package main

import (
	"context"
	"time"

	"github.com/osmai4603-collab/accountant_integration/internal/config"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/statusclient"
)

const engineStatusTimeout = 5 * time.Second

// engineStatusSource is the Control Plane composition seam for read-only
// engine status. It implements port.EngineStatusReader over the worker's
// internal service and never opens a connection to the engine database.
type engineStatusSource struct {
	client *statusclient.Client
}

func openEngineStatusSource(cfg config.Config) (*engineStatusSource, error) {
	client, err := statusclient.New(cfg.EngineStatusBaseURL, cfg.EngineStatusToken, engineStatusTimeout)
	if err != nil {
		return nil, err
	}
	return &engineStatusSource{client: client}, nil
}

func (s *engineStatusSource) StatusReader() port.EngineStatusReader {
	if s == nil {
		return nil
	}
	return s.client
}

func (s *engineStatusSource) Ping(ctx context.Context) error {
	if s == nil || s.client == nil {
		return statusclient.ErrNotConfigured
	}
	return s.client.Ping(ctx)
}

func (s *engineStatusSource) Close() {
	if s != nil && s.client != nil {
		s.client.Close()
	}
}
