// Package server provides the shared HTTP server lifecycle used by the API,
// admin and worker binaries: health probes, drain phase, graceful shutdown and
// reverse-order cleanup.
package server

import (
	"context"
	"encoding/json"
	"net/http"
	"sync/atomic"
	"time"
)

const defaultReadinessCheckTimeout = 2 * time.Second

// ReadinessCheck verifies a critical runtime dependency (for example a
// database ping). It must not be used by the liveness probe.
type ReadinessCheck func(ctx context.Context) error

// HealthRegistry tracks lifecycle state for the three standard probes.
//
// Liveness must never check external dependencies (to avoid cascading pod
// restarts). Readiness reflects both internal state and the optional critical
// dependency check. Startup only succeeds after the process is fully started.
type HealthRegistry struct {
	serviceName  string
	check        ReadinessCheck
	checkTimeout time.Duration

	started  atomic.Bool
	ready    atomic.Bool
	draining atomic.Bool
}

// NewHealthRegistry creates a registry for the given service. check may be nil
// when no critical dependency is wired yet.
func NewHealthRegistry(serviceName string, check ReadinessCheck) *HealthRegistry {
	return &HealthRegistry{
		serviceName:  serviceName,
		check:        check,
		checkTimeout: defaultReadinessCheckTimeout,
	}
}

// SetReadinessCheck installs or replaces the critical dependency check. Call it
// during initialization, before the server starts serving.
func (h *HealthRegistry) SetReadinessCheck(check ReadinessCheck) {
	h.check = check
}

// SetCheckTimeout overrides the per-readiness-check timeout. Call it during
// initialization, before the server starts serving.
func (h *HealthRegistry) SetCheckTimeout(timeout time.Duration) {
	if timeout > 0 {
		h.checkTimeout = timeout
	}
}

// MarkStarted records that initialization finished and the process is serving.
func (h *HealthRegistry) MarkStarted() {
	h.started.Store(true)
}

// MarkReady records that the process is ready to receive traffic.
func (h *HealthRegistry) MarkReady() {
	h.ready.Store(true)
}

// BeginDrain marks the process as draining. Readiness fails immediately while
// liveness keeps succeeding, so the load balancer removes the instance.
func (h *HealthRegistry) BeginDrain() {
	h.draining.Store(true)
	h.ready.Store(false)
}

// IsStarted reports whether initialization completed.
func (h *HealthRegistry) IsStarted() bool {
	return h.started.Load()
}

// IsReady reports whether the process should receive application traffic.
func (h *HealthRegistry) IsReady() bool {
	return h.started.Load() && h.ready.Load() && !h.draining.Load()
}

// IsDraining reports whether shutdown has begun.
func (h *HealthRegistry) IsDraining() bool {
	return h.draining.Load()
}

type probeResponse struct {
	Status  string `json:"status"`
	Service string `json:"service,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// LivenessHandler always returns 200 while the process is alive. It never
// checks external dependencies.
func (h *HealthRegistry) LivenessHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeProbeJSON(w, http.StatusOK, probeResponse{
			Status:  "live",
			Service: h.serviceName,
		})
	}
}

// ReadinessHandler returns 200 only when the process is started, ready and not
// draining, and the critical dependency check (if any) succeeds.
func (h *HealthRegistry) ReadinessHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.draining.Load() {
			writeProbeJSON(w, http.StatusServiceUnavailable, probeResponse{
				Status:  "not_ready",
				Service: h.serviceName,
				Reason:  "draining",
			})
			return
		}
		if !h.started.Load() {
			writeProbeJSON(w, http.StatusServiceUnavailable, probeResponse{
				Status:  "not_ready",
				Service: h.serviceName,
				Reason:  "starting",
			})
			return
		}
		if !h.ready.Load() {
			writeProbeJSON(w, http.StatusServiceUnavailable, probeResponse{
				Status:  "not_ready",
				Service: h.serviceName,
				Reason:  "not_ready",
			})
			return
		}
		if h.check != nil {
			ctx, cancel := context.WithTimeout(r.Context(), h.checkTimeout)
			defer cancel()
			if err := h.check(ctx); err != nil {
				writeProbeJSON(w, http.StatusServiceUnavailable, probeResponse{
					Status:  "not_ready",
					Service: h.serviceName,
					Reason:  "dependency_unavailable",
				})
				return
			}
		}
		writeProbeJSON(w, http.StatusOK, probeResponse{
			Status:  "ready",
			Service: h.serviceName,
		})
	}
}

// StartupHandler returns 200 only after initialization completed.
func (h *HealthRegistry) StartupHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if !h.started.Load() {
			writeProbeJSON(w, http.StatusServiceUnavailable, probeResponse{
				Status:  "starting",
				Service: h.serviceName,
				Reason:  "starting",
			})
			return
		}
		writeProbeJSON(w, http.StatusOK, probeResponse{
			Status:  "started",
			Service: h.serviceName,
		})
	}
}

// Register mounts the probes on mux. Empty paths are skipped, which allows the
// same registry to expose both standard and versioned compatibility aliases.
func (h *HealthRegistry) Register(mux *http.ServeMux, livePath, readyPath, startupPath string) {
	register := func(path string, handler http.HandlerFunc) {
		if path == "" {
			return
		}
		mux.Handle("GET "+path, handler)
	}
	register(livePath, h.LivenessHandler())
	register(readyPath, h.ReadinessHandler())
	register(startupPath, h.StartupHandler())
}

func writeProbeJSON(w http.ResponseWriter, status int, payload probeResponse) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
