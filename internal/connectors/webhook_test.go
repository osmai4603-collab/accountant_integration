package connectors

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"testing"
	"time"
)

func TestWebhookVerifier(t *testing.T) {
	secret := []byte("test-only-secret")
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	provider := SecretProviderFunc(func(context.Context, string) ([]byte, error) { return secret, nil })
	verifier, err := NewWebhookVerifier(provider)
	if err != nil {
		t.Fatal(err)
	}
	verifier.Now = func() time.Time { return now }

	body := []byte(`{"event_type":"commerce.sale.completed"}`)
	timestamp := strconv.FormatInt(now.Unix(), 10)
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(timestamp + "."))
	_, _ = mac.Write(body)
	message := RawInboundMessage{SourceSystem: "pos", Body: body, Timestamp: timestamp, Signature: "sha256=" + hex.EncodeToString(mac.Sum(nil))}
	if err := verifier.Verify(context.Background(), message); err != nil {
		t.Fatalf("valid signature rejected: %v", err)
	}

	message.Body = append(body, ' ')
	if err := verifier.Verify(context.Background(), message); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("tampered body error = %v, want ErrInvalidSignature", err)
	}
	message.Body = body
	message.Timestamp = strconv.FormatInt(now.Add(-6*time.Minute).Unix(), 10)
	if err := verifier.Verify(context.Background(), message); !errors.Is(err, ErrStaleTimestamp) {
		t.Fatalf("stale timestamp error = %v, want ErrStaleTimestamp", err)
	}
}

type rotatingSecretFake struct {
	candidates []SecretCandidate
}

func (s rotatingSecretFake) Secret(context.Context, string) ([]byte, error) {
	return nil, ErrUnknownConnector
}

func (s rotatingSecretFake) SecretCandidates(context.Context, string, []byte) ([]SecretCandidate, error) {
	return s.candidates, nil
}

func TestWebhookVerifierAcceptsPreviousKeyOnlyDuringGrace(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	current := []byte("current-secret")
	previous := []byte("previous-secret")
	provider := rotatingSecretFake{candidates: []SecretCandidate{{
		Current: current, Previous: previous, GraceUntil: now.Add(time.Minute),
	}}}
	verifier, err := NewWebhookVerifier(provider)
	if err != nil {
		t.Fatal(err)
	}
	verifier.Now = func() time.Time { return now }
	body := []byte(`{"tenant_id":"tenant","company_id":"company"}`)
	timestamp := strconv.FormatInt(now.Unix(), 10)
	sign := func(secret []byte) string {
		mac := hmac.New(sha256.New, secret)
		_, _ = mac.Write([]byte(timestamp + "."))
		_, _ = mac.Write(body)
		return hex.EncodeToString(mac.Sum(nil))
	}
	message := RawInboundMessage{SourceSystem: "pos", Body: body, Timestamp: timestamp, Signature: sign(previous)}
	if err := verifier.Verify(context.Background(), message); err != nil {
		t.Fatalf("previous key rejected during grace: %v", err)
	}
	message.Signature = sign(current)
	if err := verifier.Verify(context.Background(), message); err != nil {
		t.Fatalf("current key rejected during grace: %v", err)
	}
	now = now.Add(time.Minute)
	message.Signature = sign(previous)
	if err := verifier.Verify(context.Background(), message); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("previous key accepted at grace expiry: %v", err)
	}
}
