package connectors

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	ErrInvalidTimestamp = errors.New("webhook: invalid timestamp")
	ErrStaleTimestamp   = errors.New("webhook: timestamp outside allowed window")
	ErrInvalidSignature = errors.New("webhook: invalid signature")
	ErrUnknownConnector = errors.New("webhook: connector secret is not configured")
)

const (
	DefaultSignatureHeader = "X-Webhook-Signature"
	DefaultTimestampHeader = "X-Webhook-Timestamp"
	DefaultTolerance       = 5 * time.Minute
)

// RawInboundMessage preserves the signed request bytes until durable ingestion.
type RawInboundMessage struct {
	SourceSystem string
	Body         []byte
	Timestamp    string
	Signature    string
	ReceivedAt   time.Time
}

// SecretProvider resolves the HMAC secret for a connector without exposing it
// in logs or returned errors.
type SecretProvider interface {
	Secret(ctx context.Context, sourceSystem string) ([]byte, error)
}

type SecretProviderFunc func(context.Context, string) ([]byte, error)

func (f SecretProviderFunc) Secret(ctx context.Context, sourceSystem string) ([]byte, error) {
	return f(ctx, sourceSystem)
}

// EnvSecretProvider reads CONNECTOR_<SOURCE>_HMAC_SECRET. Connector names are
// restricted before they are translated into environment variable names.
type EnvSecretProvider struct{}

var connectorNamePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func (EnvSecretProvider) Secret(_ context.Context, sourceSystem string) ([]byte, error) {
	if !connectorNamePattern.MatchString(sourceSystem) {
		return nil, ErrUnknownConnector
	}
	name := "CONNECTOR_" + strings.NewReplacer("-", "_", ".", "_").Replace(strings.ToUpper(sourceSystem)) + "_HMAC_SECRET"
	secret, ok := os.LookupEnv(name)
	if !ok || strings.TrimSpace(secret) == "" {
		return nil, ErrUnknownConnector
	}
	return []byte(secret), nil
}

// WebhookVerifier verifies a source signature over timestamp + "." + raw body.
// The timestamp is Unix seconds and the signature is a SHA-256 hex digest,
// optionally prefixed by "sha256=".
type WebhookVerifier struct {
	Secrets   SecretProvider
	Tolerance time.Duration
	Now       func() time.Time
}

func NewWebhookVerifier(secrets SecretProvider) (*WebhookVerifier, error) {
	if secrets == nil {
		return nil, errors.New("webhook: secret provider is required")
	}
	return &WebhookVerifier{Secrets: secrets, Tolerance: DefaultTolerance, Now: time.Now}, nil
}

func (v *WebhookVerifier) Verify(ctx context.Context, message RawInboundMessage) error {
	if v == nil || v.Secrets == nil {
		return errors.New("webhook: verifier is not configured")
	}
	if message.SourceSystem == "" || len(message.Body) == 0 {
		return ErrInvalidSignature
	}
	seconds, err := strconv.ParseInt(strings.TrimSpace(message.Timestamp), 10, 64)
	if err != nil {
		return ErrInvalidTimestamp
	}
	now := time.Now
	if v.Now != nil {
		now = v.Now
	}
	tolerance := v.Tolerance
	if tolerance <= 0 {
		tolerance = DefaultTolerance
	}
	stamp := time.Unix(seconds, 0)
	if delta := now().Sub(stamp); delta > tolerance || delta < -tolerance {
		return ErrStaleTimestamp
	}

	secret, err := v.Secrets.Secret(ctx, message.SourceSystem)
	if err != nil {
		return fmt.Errorf("webhook: resolve source secret: %w", err)
	}
	signature := strings.TrimSpace(message.Signature)
	if after, ok := strings.CutPrefix(signature, "sha256="); ok {
		signature = after
	}
	provided, err := hex.DecodeString(signature)
	if err != nil || len(provided) != sha256.Size {
		return ErrInvalidSignature
	}
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(message.Timestamp))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(message.Body)
	if subtle.ConstantTimeCompare(mac.Sum(nil), provided) != 1 {
		return ErrInvalidSignature
	}
	return nil
}
