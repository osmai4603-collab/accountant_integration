package reliability

import (
	"context"
	"errors"
	"github.com/osmai4603-collab/accountant_integration/internal/tracecontext"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type fakeOutboxStore struct {
	message   reliabilityOutboxMessage
	ok        bool
	marked    string
	retryAt   time.Time
	retryCode string
}

type reliabilityOutboxMessage = OutboxMessage

func (s *fakeOutboxStore) ClaimNext(context.Context, string, time.Duration) (OutboxMessage, bool, error) {
	return s.message, s.ok, nil
}
func (s *fakeOutboxStore) MarkDelivered(_ context.Context, _ string, signature, _ string) error {
	s.marked = signature
	return nil
}
func (s *fakeOutboxStore) MarkRetry(_ context.Context, _ string, at time.Time, code, _ string) error {
	s.retryAt, s.retryCode = at, code
	return nil
}
func (s *fakeOutboxStore) MarkDeadLetter(_ context.Context, _ string, code, _ string) error {
	s.retryCode = code
	return nil
}

type failedPublisher struct{}

func (failedPublisher) Publish(context.Context, string, []byte, string, string) error {
	return http.ErrServerClosed
}

type successPublisher struct{}

func (successPublisher) Publish(context.Context, string, []byte, string, string) error { return nil }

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

func TestOutboxRelaySchedulesRetryAndRecordsDeliverySignature(t *testing.T) {
	secret := []byte("01234567890123456789012345678901")
	publisher, _ := NewSigningPublisher(secret, time.Second)
	policy := RetryPolicy{BaseDelay: time.Second, MaxDelay: time.Minute, MaxAttempts: 3, RandomInt63n: func(int64) int64 { return 0 }}
	store := &fakeOutboxStore{message: OutboxMessage{ID: "m-1", Destination: "https://example.test", Payload: []byte("{}"), IdempotencyKey: "event:POSTED", AttemptCount: 1}, ok: true}
	relay, _ := NewOutboxRelay(store, failedPublisher{}, publisher, policy, "worker-1", time.Second)
	relay.clock = func() time.Time { return time.Unix(100, 0) }
	worked, err := relay.ProcessOne(context.Background())
	if !worked || err == nil || store.retryCode != "PUBLISH_FAILED" || !store.retryAt.Equal(time.Unix(100, 0)) {
		t.Fatalf("failed delivery state worked=%v err=%v retry=%s code=%q", worked, err, store.retryAt, store.retryCode)
	}
	store.ok = true
	store.message.AttemptCount = 0
	store.retryCode = ""
	relay, _ = NewOutboxRelay(store, successPublisher{}, publisher, policy, "worker-1", time.Second)
	worked, err = relay.ProcessOne(context.Background())
	if !worked || err != nil || store.marked == "" {
		t.Fatalf("successful delivery state worked=%v err=%v signature=%q", worked, err, store.marked)
	}
}

func TestOutboxRelayMovesExhaustedMessageToDeadLetter(t *testing.T) {
	secret := []byte("01234567890123456789012345678901")
	publisher, _ := NewSigningPublisher(secret, time.Second)
	policy := RetryPolicy{BaseDelay: time.Second, MaxDelay: time.Minute, MaxAttempts: 2}
	store := &fakeOutboxStore{
		message: OutboxMessage{ID: "m-dead", Destination: "https://example.test", Payload: []byte("{}"), AttemptCount: 2},
		ok:      true,
	}
	relay, err := NewOutboxRelay(store, failedPublisher{}, publisher, policy, "worker-1", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	worked, err := relay.ProcessOne(context.Background())
	if !worked || err == nil {
		t.Fatalf("exhausted delivery worked=%v err=%v", worked, err)
	}
	if store.retryCode != "OUTBOX_ATTEMPTS_EXHAUSTED" {
		t.Fatalf("dead-letter code=%q", store.retryCode)
	}
}
