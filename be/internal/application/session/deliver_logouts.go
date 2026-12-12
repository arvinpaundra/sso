package session

import (
	"context"
	"errors"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/session"
)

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

func (u *DeliverLogouts) Execute(_ context.Context) error {
	return errors.New("not implemented: FR2-T2")
}
