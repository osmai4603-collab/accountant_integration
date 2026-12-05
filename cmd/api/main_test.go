package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/osmai4603-collab/accountant_integration/internal/connectors"
	"github.com/osmai4603-collab/accountant_integration/internal/ingestion"
)

type inboundPortFunc func(context.Context, ingestion.InboundMessage, string) (ingestion.AcceptResult, error)

func (f inboundPortFunc) Accept(ctx context.Context, message ingestion.InboundMessage, key string) (ingestion.AcceptResult, error) {
	return f(ctx, message, key)
}

func TestInboundHandlerRequiresValidSignatureBeforeAcceptance(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	secret := []byte("api-test-secret")
	verifier, err := connectors.NewWebhookVerifier(connectors.SecretProviderFunc(func(context.Context, string) ([]byte, error) {
		return secret, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	verifier.Now = func() time.Time { return now }
	called := false
	const traceparent = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	handler := inboundHandler(inboundPortFunc(func(_ context.Context, message ingestion.InboundMessage, key string) (ingestion.AcceptResult, error) {
		called = true
		if key != "idem-1" || len(message.Body) == 0 || message.SourceSystem != "pos" ||
			message.Traceparent != traceparent || message.ReceivedAt.IsZero() {
			t.Fatalf("unexpected inbound message/key: %#v %q", message, key)
		}
		return ingestion.AcceptResult{EventID: "event-1", CorrelationID: "corr-1"}, nil
	}), verifier)
	body := []byte(`{"event_type":"commerce.sale.completed"}`)
	timestamp := strconv.FormatInt(now.Unix(), 10)
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(timestamp + "."))
	_, _ = mac.Write(body)

	request := httptest.NewRequest(http.MethodPost, "/v1/inbound/pos/events", bytes.NewReader(body))
	request.SetPathValue("connector", "pos")
	request.Header.Set(connectors.DefaultTimestampHeader, timestamp)
	request.Header.Set(connectors.DefaultSignatureHeader, hex.EncodeToString(mac.Sum(nil)))
	request.Header.Set("Idempotency-Key", "idem-1")
	request.Header.Set("traceparent", traceparent)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted || !called {
		t.Fatalf("status=%d called=%v body=%s", response.Code, called, response.Body.String())
	}

	called = false
	request = httptest.NewRequest(http.MethodPost, "/v1/inbound/pos/events", bytes.NewReader(body))
	request.SetPathValue("connector", "pos")
	request.Header.Set(connectors.DefaultTimestampHeader, timestamp)
	request.Header.Set(connectors.DefaultSignatureHeader, "00")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized || called {
		t.Fatalf("invalid signature status=%d called=%v", response.Code, called)
	}
}

func TestInboundHandlerReturnsConflictForIdempotencyMismatch(t *testing.T) {
	verifier, _ := connectors.NewWebhookVerifier(connectors.SecretProviderFunc(func(context.Context, string) ([]byte, error) { return []byte("secret"), nil }))
	now := time.Now().UTC()
	verifier.Now = func() time.Time { return now }
	body := []byte(`{}`)
	timestamp := strconv.FormatInt(now.Unix(), 10)
	mac := hmac.New(sha256.New, []byte("secret"))
	_, _ = mac.Write([]byte(timestamp + "."))
	_, _ = mac.Write(body)
	handler := inboundHandler(inboundPortFunc(func(context.Context, ingestion.InboundMessage, string) (ingestion.AcceptResult, error) {
		return ingestion.AcceptResult{}, ingestion.ErrIdempotencyConflict
	}), verifier)
	request := httptest.NewRequest(http.MethodPost, "/v1/inbound/pos/events", bytes.NewReader(body))
	request.SetPathValue("connector", "pos")
	request.Header.Set(connectors.DefaultTimestampHeader, timestamp)
	request.Header.Set(connectors.DefaultSignatureHeader, hex.EncodeToString(mac.Sum(nil)))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusConflict {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}
