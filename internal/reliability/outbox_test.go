package reliability

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeOutboxStore struct {
	message      reliabilityOutboxMessage
	ok           bool
	marked       string
	retryAt      time.Time
	retryCode    string
	fencingToken int64
}

type reliabilityOutboxMessage = OutboxMessage

func (s *fakeOutboxStore) ClaimNext(context.Context, string, time.Duration) (OutboxMessage, bool, error) {
	return s.message, s.ok, nil
}
func (s *fakeOutboxStore) MarkDelivered(_ context.Context, _ string, signature, _ string, fencingToken int64) error {
	s.marked = signature
	s.fencingToken = fencingToken
	return nil
}
func (s *fakeOutboxStore) MarkRetry(_ context.Context, _ string, at time.Time, code, _ string, fencingToken int64) error {
	s.retryAt, s.retryCode = at, code
	s.fencingToken = fencingToken
	return nil
}
func (s *fakeOutboxStore) MarkDeadLetter(_ context.Context, _ string, code, _ string, fencingToken int64) error {
	s.retryCode = code
	s.fencingToken = fencingToken
	return nil
}

type failedPublisher struct{}

func (failedPublisher) Publish(context.Context, string, []byte, string, string) error {
	return errors.New("publish failed")
}

type successPublisher struct{}

func (successPublisher) Publish(context.Context, string, []byte, string, string) error { return nil }

type fakeOutboxSigner struct{}

func (fakeOutboxSigner) Sign([]byte) (string, error) { return "sha256=test-signature", nil }

func TestOutboxRelaySchedulesRetryAndRecordsDeliverySignature(t *testing.T) {
	policy := RetryPolicy{BaseDelay: time.Second, MaxDelay: time.Minute, MaxAttempts: 3, RandomInt63n: func(int64) int64 { return 0 }}
	store := &fakeOutboxStore{message: OutboxMessage{ID: "m-1", Destination: "https://example.test", Payload: []byte("{}"), IdempotencyKey: "event:POSTED", AttemptCount: 1, FencingToken: 7}, ok: true}
	relay, _ := NewOutboxRelay(store, failedPublisher{}, fakeOutboxSigner{}, policy, "worker-1", time.Second)
	relay.clock = func() time.Time { return time.Unix(100, 0) }
	worked, err := relay.ProcessOne(context.Background())
	if !worked || err == nil || store.retryCode != "PUBLISH_FAILED" || !store.retryAt.Equal(time.Unix(100, 0)) || store.fencingToken != 7 {
		t.Fatalf("failed delivery state worked=%v err=%v retry=%s code=%q", worked, err, store.retryAt, store.retryCode)
	}
	store.ok = true
	store.message.AttemptCount = 0
	store.retryCode = ""
	relay, _ = NewOutboxRelay(store, successPublisher{}, fakeOutboxSigner{}, policy, "worker-1", time.Second)
	worked, err = relay.ProcessOne(context.Background())
	if !worked || err != nil || store.marked == "" || store.fencingToken != 7 {
		t.Fatalf("successful delivery state worked=%v err=%v signature=%q", worked, err, store.marked)
	}
}

func TestOutboxRelayMovesExhaustedMessageToDeadLetter(t *testing.T) {
	policy := RetryPolicy{BaseDelay: time.Second, MaxDelay: time.Minute, MaxAttempts: 2}
	store := &fakeOutboxStore{
		message: OutboxMessage{ID: "m-dead", Destination: "https://example.test", Payload: []byte("{}"), AttemptCount: 2},
		ok:      true,
	}
	relay, err := NewOutboxRelay(store, failedPublisher{}, fakeOutboxSigner{}, policy, "worker-1", time.Second)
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
