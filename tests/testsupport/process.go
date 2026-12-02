package testsupport

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/osmai4603-collab/accountant_integration/internal/connectors"
)

const DefaultSecret = "p3-test-secret-do-not-use-in-production"

func BuildBinary(t *testing.T, packagePath string) string {
	t.Helper()
	name := strings.NewReplacer("/", "-", ".", "").Replace(packagePath)
	binary := filepath.Join(t.TempDir(), name)
	command := exec.Command("go", "build", "-o", binary, packagePath)
	command.Dir = repoRoot()
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("build %s: %v\n%s", packagePath, err, output)
	}
	return binary
}

func StartAPI(t *testing.T, fixture *SaleFixture, secret string) string {
	t.Helper()
	binary := BuildBinary(t, "./cmd/api")
	addr := availableAddress(t)
	process := startProcess(t, binary, map[string]string{
		"APP_ENV": "test", "HTTP_ADDR": addr, "INTEGRATION_DB_DSN": fixture.IntegrationDSN,
		"CONNECTOR_POS_HMAC_SECRET": secret,
	})
	baseURL := "http://" + addr
	waitReady(t, process, baseURL+"/readyz")
	return baseURL
}

func StartWorker(t *testing.T, fixture *SaleFixture) {
	t.Helper()
	binary := BuildBinary(t, "./cmd/worker")
	startProcess(t, binary, map[string]string{
		"APP_ENV": "test", "INTEGRATION_DB_DSN": fixture.IntegrationDSN, "ENGINE_DB_DSN": fixture.EngineDSN,
		"HTTP_ADDR": "", "WORKER_POLL_INTERVAL": "50ms", "WORKER_BATCH_SIZE": "1",
		"WORKER_ACTOR_ID": "p3-e2e-worker",
	})
}

func PostSignedEvent(ctx context.Context, endpoint, secret, idempotencyKey string, body []byte) (int, []byte, error) {
	timestamp := fmt.Sprintf("%d", time.Now().UTC().Unix())
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(timestamp + "."))
	_, _ = mac.Write(body)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(string(body)))
	if err != nil {
		return 0, nil, err
	}
	request.Header.Set(connectors.DefaultTimestampHeader, timestamp)
	request.Header.Set(connectors.DefaultSignatureHeader, hex.EncodeToString(mac.Sum(nil)))
	request.Header.Set("Idempotency-Key", idempotencyKey)
	response, err := (&http.Client{Timeout: 10 * time.Second}).Do(request)
	if err != nil {
		return 0, nil, err
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(response.Body)
	return response.StatusCode, responseBody, err
}

type runningProcess struct {
	command *exec.Cmd
	logPath string
	logFile *os.File
	done    chan struct{}
	mu      sync.Mutex
	waitErr error
}

func startProcess(t *testing.T, binary string, overrides map[string]string) *runningProcess {
	t.Helper()
	command := exec.Command(binary)
	command.Env = mergedEnvironment(os.Environ(), overrides)
	logPath := filepath.Join(t.TempDir(), filepath.Base(binary)+".log")
	logFile, err := os.Create(logPath)
	if err != nil {
		t.Fatalf("create subprocess log: %v", err)
	}
	command.Stdout = logFile
	command.Stderr = logFile
	if err := command.Start(); err != nil {
		_ = logFile.Close()
		t.Fatalf("start %s: %v", filepath.Base(binary), err)
	}
	process := &runningProcess{command: command, logPath: logPath, logFile: logFile, done: make(chan struct{})}
	go func() {
		waitErr := command.Wait()
		_ = logFile.Close()
		process.mu.Lock()
		process.waitErr = waitErr
		process.mu.Unlock()
		close(process.done)
	}()
	t.Cleanup(func() { process.stop(t) })
	return process
}

func (p *runningProcess) stop(t *testing.T) {
	t.Helper()
	select {
	case <-p.done:
		return
	default:
	}
	if err := p.command.Process.Signal(os.Interrupt); err != nil && !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("signal %s to stop: %v", filepath.Base(p.command.Path), err)
	}
	select {
	case <-p.done:
	case <-time.After(10 * time.Second):
		_ = p.command.Process.Kill()
		<-p.done
		t.Errorf("%s did not shut down within 10 seconds", filepath.Base(p.command.Path))
	}
	p.mu.Lock()
	err := p.waitErr
	p.mu.Unlock()
	if err != nil {
		t.Errorf("%s exited during shutdown: %v", filepath.Base(p.command.Path), err)
	}
	_ = p.logFile.Close()
}

func waitReady(t *testing.T, process *runningProcess, endpoint string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	client := &http.Client{Timeout: 300 * time.Millisecond}
	for time.Now().Before(deadline) {
		response, err := client.Get(endpoint)
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return
			}
		}
		select {
		case <-process.done:
			process.mu.Lock()
			waitErr := process.waitErr
			process.mu.Unlock()
			logs, _ := os.ReadFile(process.logPath)
			t.Fatalf("%s exited before becoming ready: %v\n%s", filepath.Base(process.command.Path), waitErr, logs)
		default:
		}
		time.Sleep(100 * time.Millisecond)
	}
	logs, _ := os.ReadFile(process.logPath)
	t.Fatalf("%s did not become ready at %s\n%s", filepath.Base(process.command.Path), endpoint, logs)
}

func availableAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve local test address: %v", err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("release local test address: %v", err)
	}
	return addr
}

func mergedEnvironment(base []string, overrides map[string]string) []string {
	values := make(map[string]string, len(base)+len(overrides))
	for _, item := range base {
		key, value, ok := strings.Cut(item, "=")
		if ok {
			values[key] = value
		}
	}
	for key, value := range overrides {
		values[key] = value
	}
	result := make([]string, 0, len(values))
	for key, value := range values {
		result = append(result, key+"="+value)
	}
	return result
}
