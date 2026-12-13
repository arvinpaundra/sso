package session

import (
	"context"
	"time"
)

// DeliveryEvent is what a notice tells its Client.
type DeliveryEvent string

const (
	EventLogout         DeliveryEvent = "logout"
	EventAccountDeleted DeliveryEvent = "account_deleted"
)

// LogoutDelivery is one notice owed to a Client: a back-channel logout after a Sign-out, or a deletion notice
// after an Account was deleted.
type LogoutDelivery struct {
	ID        int64
	Event     DeliveryEvent
	ClientID  string // the Client's client_id, the notice's audience
	Address   string // the Client's address for this event: its back-channel logout or account deletion URI
	Subject   string
	SID       string
	Attempts  int
	CreatedAt time.Time // when the notice was owed; a deletion notice's window and its iat start here
}

// LogoutDeliveryQueue holds the notices not yet delivered or given up.
type LogoutDeliveryQueue interface {
	// Due returns at most limit notices whose next attempt is due at now.
	Due(ctx context.Context, now time.Time, limit int) ([]LogoutDelivery, error)
	Delivered(ctx context.Context, id int64, at time.Time) error
	Retry(ctx context.Context, id int64, attempts int, next time.Time) error
	Failed(ctx context.Context, id int64, attempts int, at time.Time) error
}

// LogoutNotifier sends one notice to its Client.
type LogoutNotifier interface {
	Notify(ctx context.Context, d LogoutDelivery) error
}
