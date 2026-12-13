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

// LogoutDelivery is one back-channel logout notice owed to a Client after a Sign-out.
type LogoutDelivery struct {
	ID                   int64
	Event                DeliveryEvent
	ClientID             string // the Client's client_id, the logout token's audience
	BackchannelLogoutURI string
	Subject              string
	SID                  string
	Attempts             int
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
