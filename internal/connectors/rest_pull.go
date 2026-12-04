package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/osmai4603-collab/accountant_integration/internal/netguard"
)

type RESTRecordMapper func(json.RawMessage) (InboundRecord, error)

type RESTPullConfig struct {
	BaseURL      string
	CheckURL     string
	AllowedHosts []string
	CursorParam  string
	RequireHTTPS bool
	PageLimit    int
	Retries      int
	BearerToken  func(context.Context) (string, error)
	Mapper       RESTRecordMapper
}

type RESTPullConnector struct {
	config RESTPullConfig
	client *http.Client
}

type restState struct {
	NextURL string          `json:"next_url,omitempty"`
	Cursor  json.RawMessage `json:"cursor,omitempty"`
}

type restPage struct {
	Records []json.RawMessage `json:"records"`
	NextURL string            `json:"next_url"`
	Cursor  json.RawMessage   `json:"cursor,omitempty"`
}

func NewRESTPullConnector(config RESTPullConfig) (*RESTPullConnector, error) {
	client, err := netguard.NewPublicHTTPClient(20 * time.Second)
	if err != nil {
		return nil, err
	}
	return newRESTPullConnector(config, client)
}

func newRESTPullConnector(config RESTPullConfig, client *http.Client) (*RESTPullConnector, error) {
	base, err := validateRESTURL(config.BaseURL, config)
	if err != nil || client == nil || config.Mapper == nil {
		return nil, errors.New("connectors: REST pull requires a valid base URL, HTTP client, and record mapper")
	}
	if config.CheckURL != "" {
		if _, err := validateRESTURL(config.CheckURL, config); err != nil {
			return nil, errors.New("connectors: invalid REST check URL")
		}
	} else {
		config.CheckURL = base.String()
	}
	if config.PageLimit <= 0 {
		config.PageLimit = 100
	}
	if config.Retries < 0 || config.Retries > 10 {
		return nil, errors.New("connectors: REST retry count must be between 0 and 10")
	}
	config.BaseURL = base.String()
	return &RESTPullConnector{config: config, client: client}, nil
}

func (c *RESTPullConnector) Check(ctx context.Context) error {
	if c == nil || c.client == nil {
		return errors.New("connectors: REST pull connector is not configured")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.config.CheckURL, nil)
	if err != nil {
		return fmt.Errorf("connectors: create REST check request: %w", err)
	}
	if err := c.authorize(ctx, request); err != nil {
		return err
	}
	response, err := c.client.Do(request)
	if err != nil {
		return fmt.Errorf("connectors: REST check request failed: %w", err)
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	return checkHTTPResponse(response)
}

func (c *RESTPullConnector) Pull(ctx context.Context, state json.RawMessage) (Batch, json.RawMessage, error) {
	if c == nil || c.client == nil {
		return Batch{}, nil, errors.New("connectors: REST pull connector is not configured")
	}
	var current restState
	if len(state) > 0 && (!isJSONState(state) || json.Unmarshal(state, &current) != nil) {
		return Batch{}, nil, ErrInvalidState
	}
	nextURL := current.NextURL
	if nextURL == "" {
		nextURL = c.config.BaseURL
	}
	batch := Batch{}
	cursor := current.Cursor
	for pageNumber := 0; nextURL != "" && pageNumber < c.config.PageLimit; pageNumber++ {
		target, err := validateRESTURL(nextURL, c.config)
		if err != nil {
			return Batch{}, nil, fmt.Errorf("connectors: reject REST pagination URL: %w", err)
		}
		if pageNumber == 0 && current.NextURL == "" && c.config.CursorParam != "" && len(current.Cursor) > 0 {
			var cursor string
			if json.Unmarshal(current.Cursor, &cursor) == nil && cursor != "" {
				query := target.Query()
				query.Set(c.config.CursorParam, cursor)
				target.RawQuery = query.Encode()
			}
		}
		page, err := c.getPage(ctx, target.String())
		if err != nil {
			return Batch{}, nil, err
		}
		for _, rawRecord := range page.Records {
			record, err := c.config.Mapper(rawRecord)
			if err != nil {
				return Batch{}, nil, fmt.Errorf("connectors: map REST record: %w", err)
			}
			batch.Records = append(batch.Records, record)
		}
		cursor = append(json.RawMessage(nil), page.Cursor...)
		nextURL = strings.TrimSpace(page.NextURL)
		if nextURL != "" {
			reference, err := url.Parse(nextURL)
			if err != nil {
				return Batch{}, nil, fmt.Errorf("connectors: reject REST pagination URL: %w", err)
			}
			nextURL = target.ResolveReference(reference).String()
			if _, err := validateRESTURL(nextURL, c.config); err != nil {
				return Batch{}, nil, fmt.Errorf("connectors: reject REST pagination URL: %w", err)
			}
		}
	}
	nextState, err := json.Marshal(restState{NextURL: nextURL, Cursor: cursor})
	if err != nil {
		return Batch{}, nil, fmt.Errorf("connectors: encode REST cursor: %w", err)
	}
	return batch, nextState, nil
}

func (c *RESTPullConnector) getPage(ctx context.Context, target string) (restPage, error) {
	var lastErr error
	for attempt := 0; attempt <= c.config.Retries; attempt++ {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return restPage{}, fmt.Errorf("connectors: create REST pull request: %w", err)
		}
		if err := c.authorize(ctx, request); err != nil {
			return restPage{}, err
		}
		response, err := c.client.Do(request)
		if err != nil {
			return restPage{}, fmt.Errorf("connectors: REST pull request failed: %w", err)
		}
		if (response.StatusCode == http.StatusTooManyRequests || response.StatusCode == http.StatusServiceUnavailable) &&
			attempt < c.config.Retries {
			delay := retryAfter(response.Header.Get("Retry-After"), time.Now())
			_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
			response.Body.Close()
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return restPage{}, ctx.Err()
			case <-timer.C:
				continue
			}
		}
		if err := checkHTTPResponse(response); err != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
			response.Body.Close()
			return restPage{}, err
		}
		body, readErr := io.ReadAll(io.LimitReader(response.Body, 4<<20+1))
		response.Body.Close()
		if readErr != nil {
			lastErr = fmt.Errorf("connectors: read REST response: %w", readErr)
			continue
		}
		if len(body) > 4<<20 {
			return restPage{}, errors.New("connectors: REST response exceeds 4 MiB")
		}
		var page restPage
		if err := json.Unmarshal(body, &page); err != nil {
			return restPage{}, fmt.Errorf("connectors: decode REST response: %w", err)
		}
		return page, nil
	}
	if lastErr == nil {
		lastErr = errors.New("connectors: REST retries exhausted")
	}
	return restPage{}, lastErr
}

func (c *RESTPullConnector) authorize(ctx context.Context, request *http.Request) error {
	if c.config.BearerToken == nil {
		return nil
	}
	token, err := c.config.BearerToken(ctx)
	if err != nil {
		return fmt.Errorf("connectors: acquire REST bearer token: %w", err)
	}
	if strings.TrimSpace(token) == "" {
		return errors.New("connectors: REST bearer token is empty")
	}
	request.Header.Set("Authorization", "Bearer "+token)
	return nil
}

func retryAfter(value string, now time.Time) time.Duration {
	const maxDelay = 30 * time.Second
	if seconds, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && seconds >= 0 {
		if seconds > int(maxDelay/time.Second) {
			return maxDelay
		}
		return time.Duration(seconds) * time.Second
	}
	if at, err := http.ParseTime(value); err == nil {
		delay := at.Sub(now)
		if delay < 0 {
			return 0
		}
		if delay > maxDelay {
			return maxDelay
		}
		return delay
	}
	return time.Second
}

func validateRESTURL(raw string, config RESTPullConfig) (*url.URL, error) {
	target, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || target.Host == "" || target.User != nil || target.Fragment != "" ||
		(target.Scheme != "https" && target.Scheme != "http") ||
		(config.RequireHTTPS && target.Scheme != "https") {
		return nil, errors.New("connectors: URL must be an allowed HTTP(S) URL")
	}
	if err := netguard.ValidateURLHost(target.Hostname(), config.AllowedHosts); err != nil {
		return nil, err
	}
	return target, nil
}
