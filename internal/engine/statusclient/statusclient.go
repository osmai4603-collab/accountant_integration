// Package statusclient adapts the internal worker status endpoint to the
// control-plane port.EngineStatusReader contract. It lets cmd/admin check the
// engine's durable idempotency state without importing engine storage or
// opening a database connection to accountant_engine.
package statusclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
)

const (
	defaultTimeout   = 5 * time.Second
	maxResponseBytes = 64 << 10
)

// ErrNotConfigured reports a nil or partially initialized client.
var ErrNotConfigured = errors.New("statusclient: client is not configured")

// Client implements port.EngineStatusReader over the worker's internal
// read-only HTTP endpoint.
type Client struct {
	statusURL *url.URL
	readyURL  *url.URL
	token     string
	http      *http.Client
}

var _ port.EngineStatusReader = (*Client)(nil)

// New validates the base URL and shared service token and returns a client.
// The token must match the worker's ENGINE_STATUS_AUTH_TOKEN.
func New(baseURL, token string, timeout time.Duration) (*Client, error) {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		return nil, errors.New("statusclient: engine status base URL is required")
	}
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("statusclient: parse engine status base URL: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, errors.New("statusclient: engine status base URL must use http or https")
	}
	if parsed.Host == "" || parsed.User != nil {
		return nil, errors.New("statusclient: engine status base URL must contain a host and no user info")
	}
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("statusclient: engine status auth token is required")
	}
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	statusURL, err := url.JoinPath(baseURL, "internal/v1/engine/events/status")
	if err != nil {
		return nil, fmt.Errorf("statusclient: build status URL: %w", err)
	}
	readyURL, err := url.JoinPath(baseURL, "readyz")
	if err != nil {
		return nil, fmt.Errorf("statusclient: build readiness URL: %w", err)
	}
	statusParsed, _ := url.Parse(statusURL)
	readyParsed, _ := url.Parse(readyURL)
	return &Client{
		statusURL: statusParsed,
		readyURL:  readyParsed,
		token:     token,
		http: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// GetStatus queries the worker endpoint for one durable idempotency record.
func (c *Client) GetStatus(ctx context.Context, companyID uuid.UUID, sourceSystem, idempotencyKey string) (port.EngineResult, error) {
	if c == nil || c.http == nil || c.statusURL == nil {
		return port.EngineResult{}, ErrNotConfigured
	}
	if companyID == uuid.Nil || strings.TrimSpace(idempotencyKey) == "" {
		return port.EngineResult{}, errors.New("statusclient: companyID and idempotencyKey are required")
	}
	requestURL := *c.statusURL
	query := requestURL.Query()
	query.Set("company_id", companyID.String())
	query.Set("source_system", sourceSystem)
	query.Set("idempotency_key", idempotencyKey)
	requestURL.RawQuery = query.Encode()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL.String(), nil)
	if err != nil {
		return port.EngineResult{}, fmt.Errorf("statusclient: build request: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Authorization", "Bearer "+c.token)

	response, err := c.http.Do(request)
	if err != nil {
		return port.EngineResult{}, fmt.Errorf("statusclient: engine status request failed: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return port.EngineResult{}, fmt.Errorf("statusclient: read engine status response: %w", err)
	}
	if response.StatusCode == http.StatusNotFound {
		return port.EngineResult{}, fmt.Errorf("%w: engine has no record for the idempotency key", port.ErrStatusNotFound)
	}
	if response.StatusCode != http.StatusOK {
		return port.EngineResult{}, fmt.Errorf("statusclient: engine status endpoint returned %d: %s",
			response.StatusCode, strings.TrimSpace(string(body)))
	}
	var payload struct {
		Status       port.SubmissionStatus `json:"status"`
		EntryID      string                `json:"entry_id"`
		FailureClass string                `json:"failure_class"`
		FailureCode  string                `json:"failure_code"`
		Message      string                `json:"message"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return port.EngineResult{}, fmt.Errorf("statusclient: decode engine status response: %w", err)
	}
	if strings.TrimSpace(string(payload.Status)) == "" {
		return port.EngineResult{}, errors.New("statusclient: engine status response is missing status")
	}
	return port.EngineResult{
		Status:       payload.Status,
		EntryID:      payload.EntryID,
		FailureClass: payload.FailureClass,
		FailureCode:  payload.FailureCode,
		Message:      payload.Message,
	}, nil
}

// Ping verifies the worker internal endpoint is reachable and ready.
func (c *Client) Ping(ctx context.Context) error {
	if c == nil || c.http == nil || c.readyURL == nil {
		return ErrNotConfigured
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.readyURL.String(), nil)
	if err != nil {
		return fmt.Errorf("statusclient: build readiness request: %w", err)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("statusclient: engine status readiness failed: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, maxResponseBytes))
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("statusclient: engine status readiness returned %d", response.StatusCode)
	}
	return nil
}

// Close releases idle HTTP connections.
func (c *Client) Close() {
	if c != nil && c.http != nil {
		c.http.CloseIdleConnections()
	}
}
