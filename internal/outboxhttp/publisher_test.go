package outboxhttp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/osmai4603-collab/accountant_integration/internal/tracecontext"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

func TestSigningPublisherSignsAndSendsIdempotentRequest(t *testing.T) {
	var gotSignature, gotIdempotency, gotTraceparent string
	secret := []byte("01234567890123456789012345678901")
	publisher, err := NewSigningPublisher(secret, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	publisher.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		gotSignature = r.Header.Get("X-Integration-Signature")
		gotIdempotency = r.Header.Get("Idempotency-Key")
		gotTraceparent = r.Header.Get("traceparent")
		return &http.Response{StatusCode: http.StatusAccepted, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
	})}
	signature, err := publisher.Sign([]byte(`{"event_id":"e-1"}`))
	if err != nil {
		t.Fatal(err)
	}
	ctx := tracecontext.WithTraceparent(context.Background(), "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	if err := publisher.Publish(ctx, "https://receiver.test/notify", []byte(`{"event_id":"e-1"}`), "e-1:POSTED", signature); err != nil {
		t.Fatal(err)
	}
	if gotSignature != signature || gotIdempotency != "e-1:POSTED" || gotTraceparent != "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01" {
		t.Fatalf("headers signature=%q idempotency=%q traceparent=%q", gotSignature, gotIdempotency, gotTraceparent)
	}
}

func TestSigningPublisherRejectsNonPublicResolvedIPs(t *testing.T) {
	publisher, err := NewSigningPublisher([]byte("01234567890123456789012345678901"), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	transport, ok := publisher.client.Transport.(*http.Transport)
	if !ok {
		t.Fatal("publisher transport is not an HTTP transport")
	}
	for _, address := range []string{
		"127.0.0.1:443",
		"169.254.169.254:443",
		"10.0.0.1:443",
		"192.168.1.1:443",
		"[::1]:443",
		"[fc00::1]:443",
		"[::a00:1]:443",
		"[64:ff9b::a00:1]:443",
		"100.64.0.1:443",
	} {
		t.Run(address, func(t *testing.T) {
			_, err := transport.DialContext(context.Background(), "tcp", address)
			if err == nil || !strings.Contains(err.Error(), "is not public") {
				t.Fatalf("DialContext(%q) error = %v, want non-public IP rejection", address, err)
			}
		})
	}
}

func TestSigningPublisherEnforcesHTTPSAndAllowedHosts(t *testing.T) {
	publisher, err := NewSigningPublisherWithPolicy(
		[]byte("01234567890123456789012345678901"),
		time.Second,
		SigningPublisherPolicy{RequireHTTPS: true, AllowedHosts: []string{"receiver.example.test"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, destination := range []string{
		"http://receiver.example.test/notify",
		"https://other.example.test/notify",
	} {
		if err := publisher.Publish(context.Background(), destination, []byte("{}"), "idem", "sig"); err == nil {
			t.Errorf("Publish(%q) succeeded; want destination policy rejection", destination)
		}
	}
	if err := publisher.client.CheckRedirect(nil, nil); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("CheckRedirect() = %v, want ErrUseLastResponse", err)
	}
}

func TestSigningPublisherRejectsInvalidAllowlistHost(t *testing.T) {
	_, err := NewSigningPublisherWithPolicy(
		[]byte("01234567890123456789012345678901"),
		time.Second,
		SigningPublisherPolicy{AllowedHosts: []string{"https://receiver.example.test"}},
	)
	if err == nil {
		t.Fatal("publisher accepted a URL instead of a hostname in its allowlist")
	}
}
