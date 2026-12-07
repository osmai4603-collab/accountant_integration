package reliability

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/osmai4603-collab/accountant_integration/internal/tracecontext"
)

type OutboxMessage struct {
	ID             string
	EventID        string
	Destination    string
	Payload        []byte
	IdempotencyKey string
	Traceparent    string
	AttemptCount   int
	FencingToken   int64
}

type OutboxStore interface {
	ClaimNext(context.Context, string, time.Duration) (OutboxMessage, bool, error)
	MarkDelivered(context.Context, string, string, string, int64) error
	MarkRetry(context.Context, string, time.Time, string, string, int64) error
	MarkDeadLetter(context.Context, string, string, string, int64) error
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
		publishCtx := tracecontext.WithTraceparent(ctx, message.Traceparent)
		err = r.pub.Publish(publishCtx, message.Destination, message.Payload, message.IdempotencyKey, signature)
	}
	if err != nil {
		if message.AttemptCount >= r.policy.MaxAttempts {
			if markErr := r.store.MarkDeadLetter(ctx, message.ID, "OUTBOX_ATTEMPTS_EXHAUSTED", r.owner, message.FencingToken); markErr != nil {
				return true, errors.Join(err, markErr)
			}
			return true, err
		}
		next, scheduleErr := r.policy.NextRetryAt(message.AttemptCount, r.clock())
		if scheduleErr != nil {
			return true, errors.Join(err, scheduleErr)
		}
		if markErr := r.store.MarkRetry(ctx, message.ID, next, "PUBLISH_FAILED", r.owner, message.FencingToken); markErr != nil {
			return true, errors.Join(err, markErr)
		}
		return true, err
	}
	if err := r.store.MarkDelivered(ctx, message.ID, signature, r.owner, message.FencingToken); err != nil {
		return true, err
	}
	return true, nil
}
