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
	"net/http"
	"net/url"
	"strings"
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
	secret []byte
	client *http.Client
}

func NewSigningPublisher(secret []byte, timeout time.Duration) (*SigningPublisher, error) {
	if len(secret) < 32 || timeout <= 0 {
		return nil, errors.New("reliability: outbox signing requires a 32-byte secret and positive HTTP timeout")
	}
	client := &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &SigningPublisher{secret: append([]byte(nil), secret...), client: client}, nil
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
	target, err := url.Parse(destination)
	if err != nil || target.Host == "" || (target.Scheme != "https" && target.Scheme != "http") || target.User != nil {
		return errors.New("reliability: invalid outbox destination")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, target.String(), bytes.NewReader(payload))
	if err != nil {
		return errors.New("reliability: create outbox request")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", idempotencyKey)
	request.Header.Set("X-Integration-Signature", signature)
	response, err := p.client.Do(request)
	if err != nil {
		return errors.New("reliability: send outbox notification")
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("reliability: outbox receiver returned HTTP %d", response.StatusCode)
	}
	return nil
}
