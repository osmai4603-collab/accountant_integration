// Package outboxhttp delivers signed outbox notifications over HTTP. It is a
// Level 4 infrastructure adapter that implements the reliability outbox ports
// without leaking transport concerns into the reliability domain.
package outboxhttp

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/osmai4603-collab/accountant_integration/internal/netguard"
	"github.com/osmai4603-collab/accountant_integration/internal/reliability"
	"github.com/osmai4603-collab/accountant_integration/internal/tracecontext"
)

var (
	_ reliability.OutboxPublisher = (*SigningPublisher)(nil)
	_ reliability.OutboxSigner    = (*SigningPublisher)(nil)
)

type SigningPublisher struct {
	secret       []byte
	client       *http.Client
	requireHTTPS bool
	allowedHosts map[string]struct{}
}

type SigningPublisherPolicy struct {
	RequireHTTPS bool
	AllowedHosts []string
}

func NewSigningPublisher(secret []byte, timeout time.Duration) (*SigningPublisher, error) {
	return NewSigningPublisherWithPolicy(secret, timeout, SigningPublisherPolicy{RequireHTTPS: true})
}

func NewSigningPublisherWithPolicy(secret []byte, timeout time.Duration, policy SigningPublisherPolicy) (*SigningPublisher, error) {
	if len(secret) < 32 || timeout <= 0 {
		return nil, errors.New("outboxhttp: outbox signing requires a 32-byte secret and positive HTTP timeout")
	}
	allowedHosts := make(map[string]struct{}, len(policy.AllowedHosts))
	for _, host := range policy.AllowedHosts {
		normalized, err := normalizeAllowedHost(host)
		if err != nil {
			return nil, fmt.Errorf("outboxhttp: invalid outbox allowed host: %w", err)
		}
		allowedHosts[normalized] = struct{}{}
	}
	client, err := netguard.NewPublicHTTPClient(timeout)
	if err != nil {
		return nil, fmt.Errorf("outboxhttp: create SSRF-safe HTTP client: %w", err)
	}
	return &SigningPublisher{
		secret:       append([]byte(nil), secret...),
		client:       client,
		requireHTTPS: policy.RequireHTTPS,
		allowedHosts: allowedHosts,
	}, nil
}

func (p *SigningPublisher) Sign(payload []byte) (string, error) {
	if p == nil || len(p.secret) < 32 {
		return "", errors.New("outboxhttp: outbox signing secret is unavailable")
	}
	mac := hmac.New(sha256.New, p.secret)
	_, _ = mac.Write(payload)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil)), nil
}

func (p *SigningPublisher) Publish(ctx context.Context, destination string, payload []byte, idempotencyKey, signature string) error {
	if p == nil || p.client == nil {
		return errors.New("outboxhttp: outbox publisher is not configured")
	}
	target, err := url.Parse(destination)
	if err != nil || target.Host == "" || target.Opaque != "" || target.Fragment != "" || target.User != nil ||
		(target.Scheme != "https" && target.Scheme != "http") || (p.requireHTTPS && target.Scheme != "https") {
		return errors.New("outboxhttp: invalid outbox destination")
	}
	host, err := normalizeAllowedHost(target.Hostname())
	if err != nil {
		return errors.New("outboxhttp: invalid outbox destination host")
	}
	if len(p.allowedHosts) > 0 {
		if _, ok := p.allowedHosts[host]; !ok {
			return errors.New("outboxhttp: outbox destination host is not allowed")
		}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, target.String(), bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("outboxhttp: create outbox request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", idempotencyKey)
	request.Header.Set("X-Integration-Signature", signature)
	if traceparent := tracecontext.FromContext(ctx); traceparent != "" {
		request.Header.Set("traceparent", traceparent)
	}
	response, err := p.client.Do(request)
	if err != nil {
		return fmt.Errorf("outboxhttp: send outbox notification: %w", err)
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("outboxhttp: outbox receiver returned HTTP %d", response.StatusCode)
	}
	return nil
}

func normalizeAllowedHost(host string) (string, error) {
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if host == "" {
		return "", errors.New("host is empty")
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.Unmap().String(), nil
	}
	if len(host) > 253 || strings.ContainsAny(host, "/:@?#[]*") {
		return "", errors.New("host must be a DNS name or IP address without a port")
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", errors.New("host is not a valid DNS name")
		}
		for _, character := range label {
			if !(character >= 'a' && character <= 'z') && !(character >= '0' && character <= '9') && character != '-' {
				return "", errors.New("host is not a valid DNS name")
			}
		}
	}
	return host, nil
}
