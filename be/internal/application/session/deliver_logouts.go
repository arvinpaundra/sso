package session

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/session"
)

// deliveryBatch bounds the notices one run sends, so a backlog never holds the loop for long.
const deliveryBatch = 20

// maxAttempts is the number of sends before a logout notice is given up.
const maxAttempts = 5

// deletionWindow is how long a deletion notice is retried, counted from when it was owed.
const deletionWindow = 24 * time.Hour

// backoff is the wait after each failed attempt: backoff[i] follows attempt i+1.
var backoff = []time.Duration{
	time.Second,
	5 * time.Second,
	30 * time.Second,
	2 * time.Minute,
}

// longBackoff is the wait after every failed attempt past those in backoff.
const longBackoff = 15 * time.Minute

// DeliverLogouts sends the notices that are due: back-channel logouts and deletion notices. The server runs it
// every second.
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

// Execute sends every due notice at the same time, so a Client that does not answer never delays another. A
// notice that fails is retried, or given up when its retries run out; the returned error joins every failure of
// the run, so the server logs it.
func (u *DeliverLogouts) Execute(ctx context.Context) error {
	due, err := u.queue.Due(ctx, u.clock.Now(), deliveryBatch)
	if err != nil {
		return fmt.Errorf("deliver logouts: claim due notices: %w", err)
	}

	errs := make([]error, len(due))

	var wg sync.WaitGroup

	for i, delivery := range due {
		wg.Add(1)

		go func() {
			defer wg.Done()

			errs[i] = u.deliver(ctx, delivery)
		}()
	}

	wg.Wait()

	return errors.Join(errs...)
}

// deliver sends one notice and records its outcome as soon as the send ends.
func (u *DeliverLogouts) deliver(ctx context.Context, delivery session.LogoutDelivery) error {
	attempts := delivery.Attempts + 1

	sendErr := u.notifier.Notify(ctx, delivery)

	givenUp, err := u.settle(ctx, delivery, attempts, sendErr)
	if err != nil {
		return fmt.Errorf("deliver logouts: record notice %d: %w", delivery.ID, err)
	}

	if givenUp {
		return fmt.Errorf("notice %d given up after %d attempts: %w", delivery.ID, attempts, sendErr)
	}

	return nil
}

// settle stores the outcome of one attempt: delivered, failed for good, or retried after its wait. It reports
// whether the notice is given up.
func (u *DeliverLogouts) settle(ctx context.Context, delivery session.LogoutDelivery, attempts int, sendErr error) (bool, error) {
	now := u.clock.Now()

	switch {
	case sendErr == nil:
		return false, u.queue.Delivered(ctx, delivery.ID, now)
	case exhausted(delivery, attempts, now):
		return true, u.queue.Failed(ctx, delivery.ID, attempts, now)
	default:
		next := nextAttempt(delivery, attempts, now)

		return false, u.queue.Retry(ctx, delivery.ID, attempts, next)
	}
}

// exhausted reports whether a notice that failed at now, after attempts sends, is given up. A logout notice has
// maxAttempts sends; a deletion notice has until its window ends, and an attempt at the window's end is the last.
func exhausted(delivery session.LogoutDelivery, attempts int, now time.Time) bool {
	if delivery.Event == session.EventAccountDeleted {
		return !now.Before(deletionDeadline(delivery))
	}

	return attempts >= maxAttempts
}

// nextAttempt returns when a notice that failed at now, after attempts sends, is tried again. A deletion notice's
// wait is cut short so that its next attempt is no later than the end of its window.
func nextAttempt(delivery session.LogoutDelivery, attempts int, now time.Time) time.Time {
	next := now.Add(waitAfter(attempts))

	if delivery.Event == session.EventAccountDeleted {
		deadline := deletionDeadline(delivery)

		if next.After(deadline) {
			next = deadline
		}
	}

	return next
}

// waitAfter returns the wait after the given failed attempt.
func waitAfter(attempts int) time.Duration {
	if attempts <= len(backoff) {
		return backoff[attempts-1]
	}

	return longBackoff
}

// deletionDeadline is the end of a deletion notice's window: 24 hours after it was owed.
func deletionDeadline(delivery session.LogoutDelivery) time.Time {
	return delivery.CreatedAt.Add(deletionWindow)
}
