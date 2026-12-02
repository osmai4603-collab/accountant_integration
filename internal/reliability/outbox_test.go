package reliability

import (
	"context"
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
func (s *fakeOutboxStore) MarkDelivered(_ context.Context, _ string, signature string) error {
	s.marked = signature
	return nil
}
func (s *fakeOutboxStore) MarkRetry(_ context.Context, _ string, at time.Time, code string) error {
	s.retryAt, s.retryCode = at, code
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
	var gotSignature, gotIdempotency string
	secret := []byte("01234567890123456789012345678901")
	publisher, err := NewSigningPublisher(secret, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	publisher.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		gotSignature = r.Header.Get("X-Integration-Signature")
		gotIdempotency = r.Header.Get("Idempotency-Key")
		return &http.Response{StatusCode: http.StatusAccepted, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
	})}
	signature, err := publisher.Sign([]byte(`{"event_id":"e-1"}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := publisher.Publish(context.Background(), "https://receiver.test/notify", []byte(`{"event_id":"e-1"}`), "e-1:POSTED", signature); err != nil {
		t.Fatal(err)
	}
	if gotSignature != signature || gotIdempotency != "e-1:POSTED" {
		t.Fatalf("headers signature=%q idempotency=%q", gotSignature, gotIdempotency)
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
