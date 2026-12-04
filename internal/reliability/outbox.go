package reliability

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

type OutboxMessage struct {
	ID             string
	EventID        string
	Destination    string
	Payload        []byte
	IdempotencyKey string
	AttemptCount   int
}

type OutboxStore interface {
	ClaimNext(context.Context, string, time.Duration) (OutboxMessage, bool, error)
	MarkDelivered(context.Context, string, string) error
	MarkRetry(context.Context, string, time.Time, string) error
}

type OutboxPublisher interface {
	Publish(context.Context, string, []byte, string, string) error
}

type OutboxSigner interface {
	Sign([]byte) (string, error)
}

type OutboxRelay struct {
	store  OutboxStore
	pub    OutboxPublisher
	signer OutboxSigner
	policy RetryPolicy
	owner  string
	lease  time.Duration
	clock  func() time.Time
}

func NewOutboxRelay(store OutboxStore, publisher OutboxPublisher, signer OutboxSigner, policy RetryPolicy, owner string, lease time.Duration) (*OutboxRelay, error) {
	if store == nil || publisher == nil || signer == nil || strings.TrimSpace(owner) == "" || lease <= 0 || policy.MaxAttempts <= 0 {
		return nil, errors.New("reliability: outbox relay requires store, publisher, signer, owner, lease, and retry policy")
	}
	return &OutboxRelay{store: store, pub: publisher, signer: signer, policy: policy, owner: owner, lease: lease, clock: time.Now}, nil
}

func (r *OutboxRelay) ProcessOne(ctx context.Context) (bool, error) {
	message, ok, err := r.store.ClaimNext(ctx, r.owner, r.lease)
	if err != nil || !ok {
		return ok, err
	}
	signature, err := r.signer.Sign(message.Payload)
	if err == nil {
		err = r.pub.Publish(ctx, message.Destination, message.Payload, message.IdempotencyKey, signature)
	}
	if err != nil {
		if message.AttemptCount >= r.policy.MaxAttempts {
			if markErr := r.store.MarkRetry(ctx, message.ID, r.clock().Add(24*time.Hour), "OUTBOX_ATTEMPTS_EXHAUSTED"); markErr != nil {
				return true, errors.Join(err, markErr)
			}
			return true, err
		}
		next, scheduleErr := r.policy.NextRetryAt(message.AttemptCount, r.clock())
		if scheduleErr != nil {
			return true, errors.Join(err, scheduleErr)
		}
		if markErr := r.store.MarkRetry(ctx, message.ID, next, "PUBLISH_FAILED"); markErr != nil {
			return true, errors.Join(err, markErr)
		}
		return true, err
	}
	if err := r.store.MarkDelivered(ctx, message.ID, signature); err != nil {
		return true, err
	}
	return true, nil
}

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
		return nil, errors.New("reliability: outbox signing requires a 32-byte secret and positive HTTP timeout")
	}
	allowedHosts := make(map[string]struct{}, len(policy.AllowedHosts))
	for _, host := range policy.AllowedHosts {
		normalized, err := normalizeAllowedHost(host)
		if err != nil {
			return nil, fmt.Errorf("reliability: invalid outbox allowed host: %w", err)
		}
		allowedHosts[normalized] = struct{}{}
	}
	dialer := &net.Dialer{
		Timeout: timeout,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return fmt.Errorf("reliability: inspect resolved outbox address: %w", err)
			}
			ip, err := netip.ParseAddr(host)
			if err != nil {
				return fmt.Errorf("reliability: reject unresolved outbox address %q", host)
			}
			if !isPublicOutboundIP(ip) {
				return fmt.Errorf("reliability: outbox destination IP %s is not public", ip)
			}
			return nil
		},
	}
	transport := &http.Transport{
		DialContext: dialer.DialContext,
		Proxy:       nil,
	}
	client := &http.Client{
		Transport:     transport,
		Timeout:       timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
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
		return "", errors.New("reliability: outbox signing secret is unavailable")
	}
	mac := hmac.New(sha256.New, p.secret)
	_, _ = mac.Write(payload)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil)), nil
}

func (p *SigningPublisher) Publish(ctx context.Context, destination string, payload []byte, idempotencyKey, signature string) error {
	if p == nil || p.client == nil {
		return errors.New("reliability: outbox publisher is not configured")
	}
	target, err := url.Parse(destination)
	if err != nil || target.Host == "" || target.Opaque != "" || target.Fragment != "" || target.User != nil ||
		(target.Scheme != "https" && target.Scheme != "http") || (p.requireHTTPS && target.Scheme != "https") {
		return errors.New("reliability: invalid outbox destination")
	}
	host, err := normalizeAllowedHost(target.Hostname())
	if err != nil {
		return errors.New("reliability: invalid outbox destination host")
	}
	if len(p.allowedHosts) > 0 {
		if _, ok := p.allowedHosts[host]; !ok {
			return errors.New("reliability: outbox destination host is not allowed")
		}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, target.String(), bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("reliability: create outbox request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", idempotencyKey)
	request.Header.Set("X-Integration-Signature", signature)
	response, err := p.client.Do(request)
	if err != nil {
		return fmt.Errorf("reliability: send outbox notification: %w", err)
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("reliability: outbox receiver returned HTTP %d", response.StatusCode)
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

func isPublicOutboundIP(ip netip.Addr) bool {
	if !ip.IsValid() {
		return false
	}
	ip = ip.Unmap()
	if ip.Zone() != "" {
		return false
	}
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	for _, prefix := range nonPublicPrefixes {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

var nonPublicPrefixes = mustParsePrefixes(
	"0.0.0.0/8",
	"100.64.0.0/10",
	"192.0.0.0/24",
	"192.0.2.0/24",
	"192.88.99.0/24",
	"198.18.0.0/15",
	"198.51.100.0/24",
	"203.0.113.0/24",
	"240.0.0.0/4",
	"::/96",
	"64:ff9b:1::/48",
	"64:ff9b::/96",
	"100::/64",
	"2001::/23",
	"2001:db8::/32",
	"2002::/16",
)

func mustParsePrefixes(prefixes ...string) []netip.Prefix {
	parsed := make([]netip.Prefix, 0, len(prefixes))
	for _, prefix := range prefixes {
		parsed = append(parsed, netip.MustParsePrefix(prefix))
	}
	return parsed
}
