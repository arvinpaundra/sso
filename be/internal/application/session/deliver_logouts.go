package session

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/session"
)

// deliveryBatch bounds the notices one run sends, so a backlog never holds the loop for long.
const deliveryBatch = 20

// maxAttempts is the number of sends before a notice is given up.
const maxAttempts = 5

// backoff is the wait after each failed attempt: backoff[i] follows attempt i+1.
var backoff = []time.Duration{
	time.Second,
	5 * time.Second,
	30 * time.Second,
	2 * time.Minute,
}

// DeliverLogouts sends the back-channel logout notices that are due. The server runs it every second.
type DeliverLogouts struct {
	queue    session.LogoutDeliveryQueue
	notifier session.LogoutNotifier
	clock    clock.Clock
}

func NewDeliverLogouts(queue session.LogoutDeliveryQueue, notifier session.LogoutNotifier, clock clock.Clock) *DeliverLogouts {
	return &DeliverLogouts{
		queue:    queue,
		notifier: notifier,
		clock:    clock,
	}
}

// Execute sends every due notice. A notice that fails is retried, or given up after its last attempt; the
// returned error joins every failure of the run, so the server logs it.
func (u *DeliverLogouts) Execute(ctx context.Context) error {
	due, err := u.queue.Due(ctx, u.clock.Now(), deliveryBatch)
	if err != nil {
		return fmt.Errorf("deliver logouts: claim due notices: %w", err)
	}

	var errs []error

	for _, delivery := range due {
		if delivery.Event == session.EventAccountDeleted {
			errs = append(errs, errors.New("not implemented: FR7-T1"))

			continue
		}

		attempts := delivery.Attempts + 1

		sendErr := u.notifier.Notify(ctx, delivery)

		if err := u.record(ctx, delivery, attempts, sendErr); err != nil {
			errs = append(errs, fmt.Errorf("deliver logouts: record notice %d: %w", delivery.ID, err))

			continue
		}

		if sendErr != nil && attempts >= maxAttempts {
			errs = append(errs, fmt.Errorf("logout notice %d given up after %d attempts: %w", delivery.ID, attempts, sendErr))
		}
	}

	return errors.Join(errs...)
}

// record stores the outcome of one attempt: delivered, failed for good, or retried after its backoff.
func (u *DeliverLogouts) record(ctx context.Context, delivery session.LogoutDelivery, attempts int, sendErr error) error {
	now := u.clock.Now()

	switch {
	case sendErr == nil:
		return u.queue.Delivered(ctx, delivery.ID, now)
	case attempts >= maxAttempts:
		return u.queue.Failed(ctx, delivery.ID, attempts, now)
	default:
		return u.queue.Retry(ctx, delivery.ID, attempts, now.Add(backoff[attempts-1]))
	}
}
