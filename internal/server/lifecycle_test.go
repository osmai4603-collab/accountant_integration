package server

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/osmai4603-collab/accountant_integration/internal/config"
)

func testConfig() config.Config {
	return config.Config{
		AppEnv:                "test",
		ServiceName:           "test-service",
		HTTPAddr:              "127.0.0.1:0",
		ShutdownGrace:         2 * time.Second,
		HTTPReadTimeout:       time.Second,
		HTTPReadHeaderTimeout: time.Second,
		HTTPWriteTimeout:      time.Second,
		HTTPIdleTimeout:       time.Second,
		DrainDelay:            0,
	}
}

func testClient() *http.Client {
	return &http.Client{
		Timeout: time.Second,
		Transport: &http.Transport{
			DisableKeepAlives: true,
		},
	}
}

type runningServer struct {
	baseURL string
	cancel  context.CancelFunc
	done    chan error
}

func startServer(t *testing.T, cfg config.Config, handler http.Handler, health *HealthRegistry, cleanup ...CleanupFunc) *runningServer {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error = %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	lifecycle := New(cfg, testLogger(), handler, health, cleanup...)
	done := make(chan error, 1)
	go func() {
		done <- lifecycle.Serve(ctx, listener)
	}()

	return &runningServer{
		baseURL: "http://" + listener.Addr().String(),
		cancel:  cancel,
		done:    done,
	}
}

func (s *runningServer) stop(t *testing.T) error {
	t.Helper()
	s.cancel()
	select {
	case err := <-s.done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("server did not stop within timeout")
		return nil
	}
}

func waitForStatus(t *testing.T, client *http.Client, url string, want int, timeout time.Duration) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	var lastStatus int
	var lastErr error
	for time.Now().Before(deadline) {
		resp, err := client.Get(url)
		if err == nil {
			lastStatus = resp.StatusCode
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode == want {
				return
			}
		} else {
			lastErr = err
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("GET %s did not return %d within %s (last status %d, last error %v)", url, want, timeout, lastStatus, lastErr)
}

func TestNewServerAppliesAllTimeouts(t *testing.T) {
	cfg := testConfig()
	cfg.HTTPReadTimeout = 3 * time.Second
	cfg.HTTPReadHeaderTimeout = 1 * time.Second
	cfg.HTTPWriteTimeout = 4 * time.Second
	cfg.HTTPIdleTimeout = 30 * time.Second

	srv := New(cfg, testLogger(), nil, nil).NewServer()

	if srv.ReadTimeout != cfg.HTTPReadTimeout {
		t.Errorf("ReadTimeout = %s, want %s", srv.ReadTimeout, cfg.HTTPReadTimeout)
	}
	if srv.ReadHeaderTimeout != cfg.HTTPReadHeaderTimeout {
		t.Errorf("ReadHeaderTimeout = %s, want %s", srv.ReadHeaderTimeout, cfg.HTTPReadHeaderTimeout)
	}
	if srv.WriteTimeout != cfg.HTTPWriteTimeout {
		t.Errorf("WriteTimeout = %s, want %s", srv.WriteTimeout, cfg.HTTPWriteTimeout)
	}
	if srv.IdleTimeout != cfg.HTTPIdleTimeout {
		t.Errorf("IdleTimeout = %s, want %s", srv.IdleTimeout, cfg.HTTPIdleTimeout)
	}
}

func TestReadinessFlipsTo503DuringDrainWhileLivenessStays200(t *testing.T) {
	cfg := testConfig()
	cfg.DrainDelay = time.Second

	health := NewHealthRegistry(cfg.ServiceName, nil)
	mux := http.NewServeMux()
	health.Register(mux, "/livez", "/readyz", "/startupz")

	srv := startServer(t, cfg, mux, health)
	client := testClient()

	waitForStatus(t, client, srv.baseURL+"/livez", http.StatusOK, time.Second)
	waitForStatus(t, client, srv.baseURL+"/readyz", http.StatusOK, time.Second)

	// Cancel while the drain delay is still running: readiness must fail
	// immediately, but the server must keep answering liveness probes.
	srv.cancel()

	waitForStatus(t, client, srv.baseURL+"/readyz", http.StatusServiceUnavailable, 800*time.Millisecond)
	waitForStatus(t, client, srv.baseURL+"/livez", http.StatusOK, 800*time.Millisecond)

	if err := srv.stop(t); err != nil {
		t.Fatalf("Serve() error = %v", err)
	}
}

func TestInFlightRequestCompletesDuringGracefulShutdown(t *testing.T) {
	cfg := testConfig()
	cfg.DrainDelay = 0
	cfg.ShutdownGrace = 2 * time.Second

	entered := make(chan struct{})
	health := NewHealthRegistry(cfg.ServiceName, nil)
	mux := http.NewServeMux()
	health.Register(mux, "/livez", "/readyz", "/startupz")
	mux.HandleFunc("GET /slow", func(w http.ResponseWriter, _ *http.Request) {
		close(entered)
		time.Sleep(250 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("done"))
	})

	srv := startServer(t, cfg, mux, health)
	client := testClient()
	waitForStatus(t, client, srv.baseURL+"/livez", http.StatusOK, time.Second)

	type result struct {
		status int
		body   string
		err    error
	}
	resultCh := make(chan result, 1)
	go func() {
		resp, err := client.Get(srv.baseURL + "/slow")
		if err != nil {
			resultCh <- result{err: err}
			return
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		resultCh <- result{status: resp.StatusCode, body: string(body), err: err}
	}()

	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("slow handler was not entered")
	}

	srv.cancel()

	select {
	case res := <-resultCh:
		if res.err != nil {
			t.Fatalf("in-flight request error = %v", res.err)
		}
		if res.status != http.StatusOK {
			t.Fatalf("in-flight request status = %d, want %d", res.status, http.StatusOK)
		}
		if res.body != "done" {
			t.Fatalf("in-flight request body = %q, want done", res.body)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("in-flight request was not completed before shutdown")
	}

	if err := srv.stop(t); err != nil {
		t.Fatalf("Serve() error = %v", err)
	}
}

func TestCleanupRunsInReverseOrder(t *testing.T) {
	cfg := testConfig()

	var mu sync.Mutex
	var order []int
	cleanup := func(id int) CleanupFunc {
		return func(context.Context) error {
			mu.Lock()
			defer mu.Unlock()
			order = append(order, id)
			return nil
		}
	}

	health := NewHealthRegistry(cfg.ServiceName, nil)
	mux := http.NewServeMux()
	health.Register(mux, "/livez", "/readyz", "/startupz")

	srv := startServer(t, cfg, mux, health,
		cleanup(1), cleanup(2), cleanup(3))
	client := testClient()
	waitForStatus(t, client, srv.baseURL+"/livez", http.StatusOK, time.Second)

	if err := srv.stop(t); err != nil {
		t.Fatalf("Serve() error = %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	want := []int{3, 2, 1}
	if len(order) != len(want) {
		t.Fatalf("cleanup order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("cleanup order = %v, want %v", order, want)
		}
	}
}

func TestRunStillCleansUpWhenBindFails(t *testing.T) {
	cfg := testConfig()
	cfg.HTTPAddr = "127.0.0.1:99999"

	var called bool
	lifecycle := New(cfg, testLogger(), nil, nil, func(context.Context) error {
		called = true
		return nil
	})

	if err := lifecycle.Run(context.Background()); err == nil {
		t.Fatal("Run() error = nil, want bind error")
	}
	if !called {
		t.Fatal("cleanup did not run after bind failure")
	}
}

func TestRunCleanupAttemptsEveryStepAndJoinsErrors(t *testing.T) {
	firstErr := errors.New("first failure")
	secondErr := errors.New("second failure")

	var order []int
	err := RunCleanup(context.Background(), testLogger(),
		func(context.Context) error { order = append(order, 1); return firstErr },
		func(context.Context) error { order = append(order, 2); return secondErr },
		func(context.Context) error { order = append(order, 3); return nil },
	)

	if !errors.Is(err, firstErr) || !errors.Is(err, secondErr) {
		t.Fatalf("RunCleanup() error = %v, want both step errors", err)
	}
	want := []int{3, 2, 1}
	if len(order) != len(want) {
		t.Fatalf("cleanup order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("cleanup order = %v, want %v", order, want)
		}
	}
}
