package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

func TestLivenessNeverChecksDependencies(t *testing.T) {
	var calls atomic.Int32
	health := NewHealthRegistry("test-service", func(context.Context) error {
		calls.Add(1)
		return errors.New("database down")
	})
	health.MarkStarted()
	health.MarkReady()

	rec := httptest.NewRecorder()
	health.LivenessHandler()(rec, httptest.NewRequest(http.MethodGet, "/livez", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("liveness status = %d, want %d", rec.Code, http.StatusOK)
	}
	if calls.Load() != 0 {
		t.Fatalf("liveness invoked dependency check %d times, want 0", calls.Load())
	}

	health.BeginDrain()
	rec = httptest.NewRecorder()
	health.LivenessHandler()(rec, httptest.NewRequest(http.MethodGet, "/livez", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("liveness during drain = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestReadinessLifecycle(t *testing.T) {
	health := NewHealthRegistry("test-service", nil)

	rec := httptest.NewRecorder()
	health.ReadinessHandler()(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("readiness before start = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}

	health.MarkStarted()
	health.MarkReady()
	rec = httptest.NewRecorder()
	health.ReadinessHandler()(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("readiness after start = %d, want %d", rec.Code, http.StatusOK)
	}

	health.BeginDrain()
	rec = httptest.NewRecorder()
	health.ReadinessHandler()(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("readiness during drain = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
	if !health.IsDraining() {
		t.Fatal("IsDraining() = false, want true")
	}
}

func TestReadinessReportsDependencyFailure(t *testing.T) {
	health := NewHealthRegistry("test-service", func(context.Context) error {
		return errors.New("dependency unavailable")
	})
	health.MarkStarted()
	health.MarkReady()

	rec := httptest.NewRecorder()
	health.ReadinessHandler()(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("readiness with failed dependency = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}

func TestReadinessSkipsDependencyCheckWhileDraining(t *testing.T) {
	var calls atomic.Int32
	health := NewHealthRegistry("test-service", func(context.Context) error {
		calls.Add(1)
		return nil
	})
	health.MarkStarted()
	health.MarkReady()
	health.BeginDrain()

	rec := httptest.NewRecorder()
	health.ReadinessHandler()(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("readiness during drain = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
	if calls.Load() != 0 {
		t.Fatalf("dependency check called %d times during drain, want 0", calls.Load())
	}
}

func TestReadinessCheckTimeout(t *testing.T) {
	health := NewHealthRegistry("test-service", func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	})
	health.SetCheckTimeout(10 * time.Millisecond)
	health.MarkStarted()
	health.MarkReady()

	rec := httptest.NewRecorder()
	health.ReadinessHandler()(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("readiness with timed-out dependency = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}

func TestStartupProbe(t *testing.T) {
	health := NewHealthRegistry("test-service", nil)

	rec := httptest.NewRecorder()
	health.StartupHandler()(rec, httptest.NewRequest(http.MethodGet, "/startupz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("startup before initialization = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}

	health.MarkStarted()
	rec = httptest.NewRecorder()
	health.StartupHandler()(rec, httptest.NewRequest(http.MethodGet, "/startupz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("startup after initialization = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestRegisterSkipsEmptyPaths(t *testing.T) {
	health := NewHealthRegistry("test-service", nil)
	health.MarkStarted()
	health.MarkReady()

	mux := http.NewServeMux()
	health.Register(mux, "/livez", "/readyz", "")

	for _, path := range []string{"/livez", "/readyz"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s status = %d, want %d", path, rec.Code, http.StatusOK)
		}
	}
}
