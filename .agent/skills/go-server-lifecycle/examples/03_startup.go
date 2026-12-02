package lifecycle

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
)

// =============================================================================
// Phase 3: Startup (Synchronous Pre-Binding + Non-blocking Serve)
// =============================================================================
// CRITICAL:
//   1. Bind the TCP listener synchronously with net.Listen BEFORE launching
//      any goroutine so port conflicts fail fast.
//   2. Run srv.Serve(ln) in a SEPARATE goroutine so main() remains free to
//      listen for OS signals.
//
// Official sources:
//   - https://pkg.go.dev/net#Listen
//   - https://pkg.go.dev/net/http#Server.Serve
// =============================================================================

// StartServer pre-binds srv.Addr synchronously, then launches srv.Serve in a
// non-blocking goroutine. Returns an error immediately if binding fails, or a
// channel receiving unexpected runtime errors (excluding http.ErrServerClosed).
func StartServer(srv *http.Server, logger *slog.Logger) (<-chan error, error) {
	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return nil, fmt.Errorf("bind %s: %w", srv.Addr, err)
	}

	errCh := make(chan error, 1)

	go func() {
		logger.Info("server starting", "addr", ln.Addr().String())

		err := srv.Serve(ln)

		// IMPORTANT: When Shutdown() is called, Serve immediately returns
		// http.ErrServerClosed. This is EXPECTED, not an error.
		// Use errors.Is() — NOT == — for reliable comparison.
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "error", err)
			errCh <- err
			return
		}

		// ErrServerClosed means Shutdown() was called — this is normal.
		logger.Info("server stopped accepting new connections")
	}()

	return errCh, nil
}

// StartServerTLS is the TLS variant with synchronous pre-binding.
func StartServerTLS(srv *http.Server, certFile, keyFile string, logger *slog.Logger) (<-chan error, error) {
	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return nil, fmt.Errorf("bind TLS %s: %w", srv.Addr, err)
	}

	errCh := make(chan error, 1)

	go func() {
		logger.Info("server starting (TLS)", "addr", ln.Addr().String())

		err := srv.ServeTLS(ln, certFile, keyFile)

		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("TLS server failed", "error", err)
			errCh <- err
			return
		}

		logger.Info("TLS server stopped accepting new connections")
	}()

	return errCh, nil
}
